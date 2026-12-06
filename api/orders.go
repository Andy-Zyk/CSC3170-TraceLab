package main

import (
	"database/sql"
	"net/http"
	"path"
	"sort"
)

func (a *app) orders(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	return a.list(r, `
 SELECT o.id,o.status,o.courier_id,s.name AS store,i.id AS item,i.name AS dish,
        l.qty,l.unit_cents,l.qty::bigint*l.unit_cents AS total_cents,
        COALESCE((SELECT json_agg(json_build_object('batch',v.batch_id,'qty',v.qty,'lots',
            (SELECT array_agg(b.lot_id ORDER BY b.lot_id) FROM batch_input b WHERE b.batch_id=v.batch_id)) ORDER BY v.batch_id)
            FROM serving v WHERE v.line_id=l.id),'[]') AS sources
 FROM food_order o JOIN store s ON s.id=o.store_id JOIN order_line l ON l.order_id=o.id
 JOIN menu_item i ON i.id=l.item_id WHERE $1='admin' OR o.buyer=$2 ORDER BY l.id DESC`, u.Role, u.ID)
}
func (a *app) trace(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	return a.list(r, `
 SELECT l.order_id, sum(v.qty) AS portions,
        json_agg(json_build_object('batch',v.batch_id,'qty',v.qty) ORDER BY v.batch_id) AS paths
 FROM batch_input b JOIN serving v ON v.batch_id=b.batch_id JOIN order_line l ON l.id=v.line_id
 WHERE b.lot_id=$1 GROUP BY l.order_id ORDER BY l.order_id`, r.PathValue("lot"))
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
		return nil, problem{400, "份数须为正整数且在数据库范围内"}
	}
	var id string
	e := a.db.QueryRowContext(r.Context(), `
 WITH dish AS (SELECT * FROM menu_item WHERE id=$1),
 header AS (INSERT INTO food_order(buyer,store_id) SELECT $2,store_id FROM dish RETURNING id)
 INSERT INTO order_line(order_id,item_id,qty,unit_cents) SELECT h.id,d.id,$3,d.price_cents FROM header h CROSS JOIN dish d RETURNING order_id`, in.Item, u.ID, in.Qty).Scan(&id)
	if e == sql.ErrNoRows {
		return nil, problem{404, "菜品不存在"}
	}
	return map[string]string{"id": id}, e
}

type order struct {
	status, buyer string
	courier       sql.NullString
}

func lockOrder(tx *sql.Tx, id string, u user) (order, error) {
	var o order
	e := tx.QueryRow(`SELECT status,buyer,courier_id FROM food_order WHERE id=$1 FOR UPDATE`, id).Scan(&o.status, &o.buyer, &o.courier)
	if e == sql.ErrNoRows || (e == nil && u.Role == "student" && o.buyer != u.ID) {
		return o, problem{404, "找不到订单"}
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
	o, e := lockOrder(tx, id, u)
	if e != nil {
		return nil, e
	}
	switch path.Base(r.URL.Path) {
	case "receive":
		if o.status != "delivery" {
			return nil, problem{409, "只有配送中的订单可确认收货"}
		}
		_, e = tx.Exec("UPDATE food_order SET status='completed' WHERE id=$1", id)
	case "edit":
		if o.status != "pending" {
			return nil, problem{409, "只有待配送订单可修改"}
		}
		var in struct{ Qty int }
		if e = input(r, &in); e != nil {
			return nil, e
		}
		if in.Qty < 1 || in.Qty > 2147483647 {
			return nil, problem{400, "份数无效"}
		}
		_, e = tx.Exec("UPDATE order_line SET qty=$1 WHERE order_id=$2", in.Qty, id)
	case "assign":
		if o.status != "pending" {
			return nil, problem{409, "只有待配送订单可分派"}
		}
		var in struct{ Courier string }
		if e = input(r, &in); e != nil {
			return nil, e
		}
		var res sql.Result
		res, e = tx.Exec("UPDATE food_order SET courier_id=$1 WHERE id=$2 AND EXISTS(SELECT 1 FROM courier WHERE id=$1)", in.Courier, id)
		if e == nil {
			n, err := res.RowsAffected()
			if err != nil {
				return nil, err
			}
			if n == 0 {
				return nil, problem{404, "配送员不存在"}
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
	o, e := lockOrder(tx, id, u)
	if e != nil {
		return nil, e
	}
	if o.status != "pending" || !o.courier.Valid {
		return nil, problem{409, "请先为待配送订单分派配送员"}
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
			return nil, problem{400, "配餐份数与订单不符"}
		}
		var dish string
		e = tx.QueryRow("SELECT item_id FROM kitchen_batch WHERE id=$1 FOR UPDATE", k).Scan(&dish)
		if e == sql.ErrNoRows || (e == nil && dish != item) {
			return nil, problem{400, "锅次与菜品不符"}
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
			return nil, problem{409, "锅次余量不足，请刷新"}
		}
		if _, e = tx.Exec("INSERT INTO serving(line_id,batch_id,qty) VALUES($1,$2,$3)", line, k, n); e != nil {
			return nil, e
		}
		qty -= n
	}
	if qty != 0 {
		return nil, problem{400, "请为订单的每一份餐选择锅次"}
	}
	if _, e = tx.Exec("UPDATE food_order SET status='delivery' WHERE id=$1", id); e != nil {
		return nil, e
	}
	return true, tx.Commit()
}
