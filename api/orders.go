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
        o.store_id, s.name AS store, o.created_at,
        COALESCE((SELECT SUM(l.qty::bigint * l.unit_cents) FROM order_line l WHERE l.order_id = o.id), 0) AS total_cents,
        COALESCE((SELECT json_agg(json_build_object(
            'line_id', l.id,
            'item', i.id,
            'dish', i.name,
            'qty', l.qty,
            'unit_cents', l.unit_cents,
            'line_total_cents', l.qty::bigint * l.unit_cents,
            'sources', COALESCE((SELECT json_agg(json_build_object(
                'batch', v.batch_id,
                'qty', v.qty,
                'lots', COALESCE((SELECT array_agg(b.lot_id ORDER BY b.lot_id) FROM batch_input b WHERE b.batch_id = v.batch_id), '{}')
            ) ORDER BY v.batch_id) FROM serving v WHERE v.line_id = l.id), '[]')
        ) ORDER BY i.id)
        FROM order_line l JOIN menu_item i ON i.id = l.item_id WHERE l.order_id = o.id), '[]') AS lines
 FROM food_order o
 JOIN store s ON s.id = o.store_id
 LEFT JOIN courier c ON c.id = o.courier_id`

func (a *app) orders(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	return a.list(r, orderSelectColumns+`
 WHERE ($1 = 'admin' OR o.buyer = $2)
   AND ($3 = '' OR o.status = $3)
 ORDER BY o.created_at DESC, o.id DESC`, u.Role, u.ID, status)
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
 SELECT o.id AS order_id, o.status,
        string_agg(DISTINCT i.name, ', ' ORDER BY i.name) AS dish,
        COALESCE((SELECT SUM(ol.qty::bigint * ol.unit_cents) FROM order_line ol WHERE ol.order_id = o.id), 0) AS total_cents,
        sum(v.qty) AS portions,
        json_agg(json_build_object('batch', v.batch_id, 'item', l.item_id, 'dish', i.name, 'qty', v.qty) ORDER BY v.batch_id, l.item_id) AS paths
 FROM batch_input b
 JOIN serving v ON v.batch_id = b.batch_id
 JOIN order_line l ON l.id = v.line_id
 JOIN food_order o ON o.id = l.order_id
 JOIN menu_item i ON i.id = l.item_id
 WHERE b.lot_id = $1
 GROUP BY o.id, o.status
 ORDER BY o.id`, lot)
}

type itemQty struct {
	Item string `json:"item"`
	Qty  int    `json:"qty"`
}

func normalizeItems(singleItem string, singleQty int, items []itemQty) (map[string]int, error) {
	if len(items) == 0 && singleItem != "" {
		items = []itemQty{{Item: singleItem, Qty: singleQty}}
	}
	if len(items) == 0 {
		return nil, problem{400, "Order must contain at least one item"}
	}
	merged := make(map[string]int, len(items))
	for _, it := range items {
		id := strings.TrimSpace(it.Item)
		if id == "" {
			return nil, problem{400, "Item ID is required"}
		}
		if it.Qty < 1 || it.Qty > 2147483647 {
			return nil, problem{400, "Quantity must be a positive integer"}
		}
		if merged[id] > 2147483647-it.Qty {
			return nil, problem{400, "Quantity exceeds limit"}
		}
		merged[id] += it.Qty
	}
	return merged, nil
}

func (a *app) create(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	var in struct {
		Item  string    `json:"item"`
		Qty   int       `json:"qty"`
		Items []itemQty `json:"items"`
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	merged, err := normalizeItems(in.Item, in.Qty, in.Items)
	if err != nil {
		return nil, err
	}

	tx, e := a.db.BeginTx(r.Context(), nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()

	itemIDs := make([]string, 0, len(merged))
	for id := range merged {
		itemIDs = append(itemIDs, id)
	}
	sort.Strings(itemIDs)

	var storeID string
	prices := make(map[string]int, len(itemIDs))
	const lookupItemSQL = `SELECT store_id, price_cents FROM menu_item WHERE id = $1`
	for _, itemID := range itemIDs {
		a.traceSQL("POST /api/orders lookup price", lookupItemSQL, itemID)
		var sID string
		var price int
		e = tx.QueryRow(lookupItemSQL, itemID).Scan(&sID, &price)
		if e == sql.ErrNoRows {
			return nil, problem{404, "Menu item not found: " + itemID}
		}
		if e != nil {
			return nil, e
		}
		if storeID == "" {
			storeID = sID
		} else if storeID != sID {
			return nil, problem{400, "All items in an order must belong to the same store"}
		}
		prices[itemID] = price
	}

	const insertOrderSQL = `INSERT INTO food_order(buyer, store_id) VALUES ($1, $2) RETURNING id`
	a.traceSQL("POST /api/orders header", insertOrderSQL, u.ID, storeID)
	var orderID string
	if e = tx.QueryRow(insertOrderSQL, u.ID, storeID).Scan(&orderID); e != nil {
		return nil, e
	}

	const insertLineSQL = `INSERT INTO order_line(order_id, item_id, qty, unit_cents) VALUES ($1, $2, $3, $4)`
	for _, itemID := range itemIDs {
		a.traceSQL("POST /api/orders line", insertLineSQL, orderID, itemID, merged[itemID], prices[itemID])
		if _, e = tx.Exec(insertLineSQL, orderID, itemID, merged[itemID], prices[itemID]); e != nil {
			return nil, e
		}
	}

	if e = tx.Commit(); e != nil {
		return nil, e
	}
	return map[string]string{"id": orderID}, nil
}

type order struct {
	status, buyer, storeID string
	courier                sql.NullString
}

func (a *app) lockOrder(tx *sql.Tx, id string, u user) (order, error) {
	const q = `SELECT status, buyer, store_id, courier_id FROM food_order WHERE id=$1 FOR UPDATE`
	a.traceSQL("LOCK order", q, id)
	var o order
	e := tx.QueryRow(q, id).Scan(&o.status, &o.buyer, &o.storeID, &o.courier)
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
		var in struct {
			Qty   int       `json:"qty"`
			Items []itemQty `json:"items"`
		}
		if e = input(r, &in); e != nil {
			return nil, e
		}

		// Load existing order lines to preserve historical unit_cents snapshots.
		existing := make(map[string]int)
		rows, err := tx.Query(`SELECT item_id, unit_cents FROM order_line WHERE order_id = $1`, id)
		if err != nil {
			return nil, err
		}
		var firstItem string
		for rows.Next() {
			var itemID string
			var unitCents int
			if err := rows.Scan(&itemID, &unitCents); err != nil {
				rows.Close()
				return nil, err
			}
			if firstItem == "" {
				firstItem = itemID
			}
			existing[itemID] = unitCents
		}
		rows.Close()

		// Support legacy single-line {qty} payload when order has 1 line.
		if len(in.Items) == 0 && len(existing) == 1 {
			in.Items = []itemQty{{Item: firstItem, Qty: in.Qty}}
		}
		merged, err := normalizeItems("", 0, in.Items)
		if err != nil {
			return nil, err
		}

		itemIDs := make([]string, 0, len(merged))
		for itemID := range merged {
			itemIDs = append(itemIDs, itemID)
		}
		sort.Strings(itemIDs)

		// Verify every item belongs to the order's store; keep existing unit_cents, price new items at current menu price.
		targetPrices := make(map[string]int, len(itemIDs))
		for _, itemID := range itemIDs {
			var sID string
			var currentPrice int
			e = tx.QueryRow(`SELECT store_id, price_cents FROM menu_item WHERE id = $1`, itemID).Scan(&sID, &currentPrice)
			if e == sql.ErrNoRows {
				return nil, problem{404, "Menu item not found: " + itemID}
			}
			if e != nil {
				return nil, e
			}
			if sID != o.storeID {
				return nil, problem{400, "Cannot add item from a different store to this order"}
			}
			if oldPrice, ok := existing[itemID]; ok {
				targetPrices[itemID] = oldPrice
			} else {
				targetPrices[itemID] = currentPrice
			}
		}

		// Remove omitted items, update existing items, insert new items.
		for oldItem := range existing {
			if _, keep := merged[oldItem]; !keep {
				if _, e = tx.Exec(`DELETE FROM order_line WHERE order_id = $1 AND item_id = $2`, id, oldItem); e != nil {
					return nil, e
				}
			}
		}
		for _, itemID := range itemIDs {
			if _, ok := existing[itemID]; ok {
				const q = `UPDATE order_line SET qty = $1 WHERE order_id = $2 AND item_id = $3`
				a.traceSQL("POST /api/orders/"+id+"/edit update", q, merged[itemID], id, itemID)
				if _, e = tx.Exec(q, merged[itemID], id, itemID); e != nil {
					return nil, e
				}
			} else {
				const q = `INSERT INTO order_line(order_id, item_id, qty, unit_cents) VALUES ($1, $2, $3, $4)`
				a.traceSQL("POST /api/orders/"+id+"/edit insert", q, id, itemID, merged[itemID], targetPrices[itemID])
				if _, e = tx.Exec(q, id, itemID, merged[itemID], targetPrices[itemID]); e != nil {
					return nil, e
				}
			}
		}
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
	var in struct {
		Batches map[string]int            `json:"batches"`
		Lines   map[string]map[string]int `json:"lines"`
	}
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

	type orderLineInfo struct {
		lineID int64
		itemID string
		qty    int
	}
	rows, e := tx.Query(`SELECT id, item_id, qty FROM order_line WHERE order_id = $1 ORDER BY item_id`, id)
	if e != nil {
		return nil, e
	}
	linesByItem := make(map[string]orderLineInfo)
	var singleItem string
	for rows.Next() {
		var l orderLineInfo
		if e = rows.Scan(&l.lineID, &l.itemID, &l.qty); e != nil {
			rows.Close()
			return nil, e
		}
		if singleItem == "" {
			singleItem = l.itemID
		}
		linesByItem[l.itemID] = l
	}
	rows.Close()
	if len(linesByItem) == 0 {
		return nil, problem{409, "Order has no lines to dispatch"}
	}

	// Support legacy single-line {batches: {K31: 1}} payload when order has 1 line.
	allocByItem := in.Lines
	if len(allocByItem) == 0 && len(in.Batches) > 0 {
		if len(linesByItem) != 1 {
			return nil, problem{400, "Multi-item orders must allocate batches per item via lines"}
		}
		allocByItem = map[string]map[string]int{singleItem: in.Batches}
	}

	// Validate every line has allocations and collect all batch IDs for deadlock-free lock ordering.
	type allocEntry struct {
		lineID  int64
		itemID  string
		batchID string
		qty     int
	}
	batchSet := make(map[string]struct{})
	var entries []allocEntry
	for itemID, line := range linesByItem {
		batchMap := allocByItem[itemID]
		sum := 0
		for batchID, n := range batchMap {
			if n < 1 || n > line.qty {
				return nil, problem{400, "Allocated batch quantities do not match order quantity"}
			}
			sum += n
			batchSet[batchID] = struct{}{}
			entries = append(entries, allocEntry{
				lineID:  line.lineID,
				itemID:  itemID,
				batchID: batchID,
				qty:     n,
			})
		}
		if sum != line.qty {
			return nil, problem{400, "Total allocated portions must equal the ordered quantity for " + itemID}
		}
	}
	for itemID := range allocByItem {
		if _, ok := linesByItem[itemID]; !ok {
			return nil, problem{400, "Allocation references item not in order: " + itemID}
		}
	}

	// Lock all referenced kitchen batches in ascending batch_id order across concurrent dispatches.
	batchKeys := make([]string, 0, len(batchSet))
	for k := range batchSet {
		batchKeys = append(batchKeys, k)
	}
	sort.Strings(batchKeys)
	batchDish := make(map[string]string, len(batchKeys))
	for _, k := range batchKeys {
		const lockBatchSQL = "SELECT item_id FROM kitchen_batch WHERE id=$1 FOR UPDATE"
		a.traceSQL("DISPATCH lock batch", lockBatchSQL, k)
		var dish string
		e = tx.QueryRow(lockBatchSQL, k).Scan(&dish)
		if e == sql.ErrNoRows {
			return nil, problem{400, "Selected kitchen batch does not exist: " + k}
		}
		if e != nil {
			return nil, e
		}
		batchDish[k] = dish
	}

	// Sort entries by batch_id, line_id for deterministic execution.
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].batchID != entries[j].batchID {
			return entries[i].batchID < entries[j].batchID
		}
		return entries[i].lineID < entries[j].lineID
	})

	for _, ent := range entries {
		if batchDish[ent.batchID] != ent.itemID {
			return nil, problem{400, "Selected kitchen batch does not match the ordered dish"}
		}
		// At READ COMMITTED, this statement sees servings committed by the previous lock holder.
		var remaining int
		if e = tx.QueryRow("SELECT remaining FROM available_batch WHERE id=$1", ent.batchID).Scan(&remaining); e != nil {
			return nil, e
		}
		if ent.qty > remaining {
			return nil, problem{409, "Insufficient remaining portions in batch " + ent.batchID + "; please refresh"}
		}
		const insertServingSQL = "INSERT INTO serving(line_id,batch_id,qty) VALUES($1,$2,$3)"
		a.traceSQL("DISPATCH insert serving", insertServingSQL, ent.lineID, ent.batchID, ent.qty)
		if _, e = tx.Exec(insertServingSQL, ent.lineID, ent.batchID, ent.qty); e != nil {
			return nil, e
		}
	}

	const updateOrderSQL = "UPDATE food_order SET status='delivery' WHERE id=$1"
	a.traceSQL("DISPATCH update order", updateOrderSQL, id)
	if _, e = tx.Exec(updateOrderSQL, id); e != nil {
		return nil, e
	}
	return true, tx.Commit()
}
