package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"path"
	"sort"
	"strings"
)

const orderSelectColumns = `
 SELECT o.id, o.buyer, o.status, o.courier_id, c.name AS courier_name,
        o.store_id, s.name AS store, i.id AS item, i.name AS dish,
        l.qty, l.unit_cents, l.qty::bigint * l.unit_cents AS total_cents,
        o.created_at,
        COALESCE((SELECT json_agg(json_build_object('batch', v.batch_id, 'qty', v.qty, 'lots',
            COALESCE((SELECT array_agg(b.lot_id ORDER BY b.lot_id) FROM batch_input b WHERE b.batch_id = v.batch_id), '{}')) ORDER BY v.batch_id)
            FROM serving v WHERE v.line_id = l.id), '[]') AS sources
 FROM food_order o
 JOIN store s ON s.id = o.store_id
 JOIN order_line l ON l.order_id = o.id
 JOIN menu_item i ON i.id = l.item_id
 LEFT JOIN courier c ON c.id = o.courier_id`

func (a *app) orders(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	return a.list(r, orderSelectColumns+`
 WHERE ($1 = 'admin' OR o.buyer = $2)
   AND ($3 = '' OR o.status = $3)
 ORDER BY l.id DESC`, u.Role, u.ID, status)
}

func (a *app) orderDetail(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	id := r.PathValue("id")
	q := `SELECT row_to_json(row_data) FROM (` + orderSelectColumns + `
 WHERE o.id = $1 AND ($2 = 'admin' OR o.buyer = $3)) row_data`
	a.traceSQL("GET /api/orders/"+id, q, id, u.Role, u.ID)
	var result json.RawMessage
	e := a.db.QueryRowContext(r.Context(), q, id, u.Role, u.ID).Scan(&result)
	if e == sql.ErrNoRows {
		return nil, problem{404, "Order not found"}
	}
	return result, e
}

func (a *app) trace(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	lot := strings.TrimSpace(r.PathValue("lot"))
	return a.list(r, `
 SELECT l.order_id, o.status, i.name AS dish,
        l.qty::bigint * l.unit_cents AS total_cents,
        sum(v.qty) AS portions,
        json_agg(json_build_object('batch', v.batch_id, 'qty', v.qty) ORDER BY v.batch_id) AS paths
 FROM batch_input b
 JOIN serving v ON v.batch_id = b.batch_id
 JOIN order_line l ON l.id = v.line_id
 JOIN food_order o ON o.id = l.order_id
 JOIN menu_item i ON i.id = l.item_id
 WHERE b.lot_id = $1
 GROUP BY l.order_id, o.status, i.name, l.qty, l.unit_cents
 ORDER BY l.order_id`, lot)
}

func (a *app) create(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	var in struct {
		Item string
		Qty  int
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	if in.Qty < 1 || in.Qty > 2147483647 {
		return nil, problem{400, "Quantity must be a positive integer"}
	}
	const q = `
 WITH dish AS (SELECT * FROM menu_item WHERE id=$1),
 header AS (INSERT INTO food_order(buyer,store_id) SELECT $2,store_id FROM dish RETURNING id)
 INSERT INTO order_line(order_id,item_id,qty,unit_cents) SELECT h.id,d.id,$3,d.price_cents FROM header h CROSS JOIN dish d RETURNING order_id`
	a.traceSQL("POST /api/orders", q, in.Item, u.ID, in.Qty)
	var id string
	e := a.db.QueryRowContext(r.Context(), q, in.Item, u.ID, in.Qty).Scan(&id)
	if e == sql.ErrNoRows {
		return nil, problem{404, "Menu item not found"}
	}
	return map[string]string{"id": id}, e
}

type order struct {
	status, buyer string
	courier       sql.NullString
}

func (a *app) lockOrder(tx *sql.Tx, id string, u user) (order, error) {
	const q = `SELECT status,buyer,courier_id FROM food_order WHERE id=$1 FOR UPDATE`
	a.traceSQL("LOCK order", q, id)
	var o order
	e := tx.QueryRow(q, id).Scan(&o.status, &o.buyer, &o.courier)
	if e == sql.ErrNoRows || (e == nil && u.Role == "student" && o.buyer != u.ID) {
		return o, problem{404, "Order not found"}
	}
	return o, e
}

func (a *app) change(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	o, e := a.lockOrder(tx, id, u)
	if e != nil {
		return nil, e
	}
	switch path.Base(r.URL.Path) {
	case "receive":
		if o.status != "delivery" {
			return nil, problem{409, "Cannot confirm receipt: order is not in delivery"}
		}
		const q = "UPDATE food_order SET status='completed' WHERE id=$1"
		a.traceSQL("POST /api/orders/"+id+"/receive", q, id)
		_, e = tx.Exec(q, id)
	case "edit":
		if o.status != "pending" {
			return nil, problem{409, "Cannot edit order: only orders awaiting dispatch can be modified"}
		}
		var in struct{ Qty int }
		if e = input(r, &in); e != nil {
			return nil, e
		}
		if in.Qty < 1 || in.Qty > 2147483647 {
			return nil, problem{400, "Quantity must be a positive integer"}
		}
		const q = "UPDATE order_line SET qty=$1 WHERE order_id=$2"
		a.traceSQL("POST /api/orders/"+id+"/edit", q, in.Qty, id)
		_, e = tx.Exec(q, in.Qty, id)
	case "assign":
		if o.status != "pending" {
			return nil, problem{409, "Only orders awaiting dispatch can be assigned a courier"}
		}
		var in struct{ Courier string }
		if e = input(r, &in); e != nil {
			return nil, e
		}
		in.Courier = strings.TrimSpace(in.Courier)
		const q = "UPDATE food_order SET courier_id=$1 WHERE id=$2 AND EXISTS(SELECT 1 FROM courier WHERE id=$1)"
		a.traceSQL("POST /api/orders/"+id+"/assign", q, in.Courier, id)
		var res sql.Result
		res, e = tx.Exec(q, in.Courier, id)
		if e == nil {
			n, err := res.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, problem{404, "Courier does not exist"}
			}
		}
	}
	if e != nil {
		return nil, e
	}
	return true, tx.Commit()
}

func (a *app) dispatch(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	var in struct{ Batches map[string]int }
	if e := input(r, &in); e != nil {
		return nil, e
	}
	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	id := r.PathValue("id")
	o, e := a.lockOrder(tx, id, u)
	if e != nil {
		return nil, e
	}
	if o.status != "pending" || !o.courier.Valid {
		return nil, problem{409, "Assign a courier to an awaiting-dispatch order before dispatching"}
	}
	var line int64
	var item string
	var qty int
	e = tx.QueryRow("SELECT id,item_id,qty FROM order_line WHERE order_id=$1", id).Scan(&line, &item, &qty)
	if e != nil {
		return nil, e
	}
	// Lock shared batches in the same order across concurrent dispatches.
	keys := make([]string, 0, len(in.Batches))
	for k := range in.Batches {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		n := in.Batches[k]
		if n < 1 || n > qty {
			return nil, problem{400, "Allocated batch quantities do not match order quantity"}
		}
		const lockBatchSQL = "SELECT item_id FROM kitchen_batch WHERE id=$1 FOR UPDATE"
		a.traceSQL("DISPATCH lock batch", lockBatchSQL, k)
		var dish string
		e = tx.QueryRow(lockBatchSQL, k).Scan(&dish)
		if e == sql.ErrNoRows || (e == nil && dish != item) {
			return nil, problem{400, "Selected kitchen batch does not match the ordered dish"}
		}
		if e != nil {
			return nil, e
		}
		// At READ COMMITTED, this statement sees servings committed by the previous lock holder.
		var remaining int
		e = tx.QueryRow("SELECT remaining FROM available_batch WHERE id=$1", k).Scan(&remaining)
		if e != nil {
			return nil, e
		}
		if n > remaining {
			return nil, problem{409, "Insufficient remaining portions in batch " + k + "; please refresh"}
		}
		const insertServingSQL = "INSERT INTO serving(line_id,batch_id,qty) VALUES($1,$2,$3)"
		a.traceSQL("DISPATCH insert serving", insertServingSQL, line, k, n)
		if _, e = tx.Exec(insertServingSQL, line, k, n); e != nil {
			return nil, e
		}
		qty -= n
	}
	if qty != 0 {
		return nil, problem{400, "Total allocated portions must equal the ordered quantity"}
	}
	const updateOrderSQL = "UPDATE food_order SET status='delivery' WHERE id=$1"
	a.traceSQL("DISPATCH update order", updateOrderSQL, id)
	if _, e = tx.Exec(updateOrderSQL, id); e != nil {
		return nil, e
	}
	return true, tx.Commit()
}
