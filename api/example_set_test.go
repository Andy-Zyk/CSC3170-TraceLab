package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// TestExampleSetF01ToF25AndBoundaries verifies the complete CSC3170 Example Set
// (pages 6-7: F01-F25 standard workflow and F-E1-F-E4 boundary cases) from db/seeds/example.sql.
func TestExampleSetF01ToF25AndBoundaries(t *testing.T) {
	t.Run("F01-F25", testExampleWorkflow)
	t.Run("F-E1", testExampleZeroQuantity)
	t.Run("F-E2", testExampleEditDispatched)
	t.Run("F-E3", testExampleEarlyReceipt)
	t.Run("F-E4", testExampleUnknownCourier)
}

func newExampleServer(t *testing.T) (*sql.DB, *httptest.Server) {
	t.Helper()
	db := openTestDB(t)
	resetWithSQLFiles(t, db,
		filepath.Join("..", "db", "01_schema.sql"),
		filepath.Join("..", "db", "seeds", "example.sql"),
	)

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	t.Cleanup(srv.Close)
	return db, srv
}

func testExampleWorkflow(t *testing.T) {
	_, srv := newExampleServer(t)
	student := newTestClient(t)
	admin := newTestClient(t)

	// F01: Student register zhen001 / Zhen12345 / Xuesheng Zhen.
	var regUser user
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/register", map[string]string{
		"username": "zhen001", "password": "Zhen12345", "display_name": "Xuesheng Zhen", "phone": "",
	}, &regUser); code != 200 || regUser.ID != "zhen001" || regUser.Role != "student" {
		t.Fatalf("F01 register failed: code=%d user=%+v", code, regUser)
	}

	// F02: Student log in.
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")

	// F03: Student complete profile Tel: 13800000001.
	var prof user
	if code := doJSON(t, student, http.MethodPatch, srv.URL+"/api/me", map[string]string{
		"display_name": "Xuesheng Zhen", "phone": "13800000001",
	}, &prof); code != 200 || prof.Phone != "13800000001" {
		t.Fatalf("F03 profile failed: code=%d user=%+v", code, prof)
	}

	// F04: Order S01 M01 qty 2 -> O1 total CNY 24 (2400 cents), Awaiting dispatch.
	var c1 struct{ ID string `json:"id"` }
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M01", "qty": 2}},
	}, &c1); code != 200 {
		t.Fatalf("F04 expected 200, got %d", code)
	}
	o1ID := c1.ID
	var o1 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 || o1.StoreID != "S01" || o1.TotalCents != 2400 || o1.Status != "pending" {
		t.Fatalf("F04 unexpected O1: code=%d order=%+v", code, o1)
	}

	// F05: Edit O1 M01 qty -> 3, total CNY 36 (3600 cents), still pending, no duplicate.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/edit", map[string]any{
		"items": []map[string]any{{"item": "M01", "qty": 3}},
	}, nil); code != 200 {
		t.Fatalf("F05 expected 200, got %d", code)
	}
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 || o1.TotalCents != 3600 || o1.Status != "pending" {
		t.Fatalf("F05 unexpected O1: code=%d order=%+v", code, o1)
	}

	// F06: Order S02 M02 qty 1 -> O2 total CNY 15 (1500 cents), Awaiting dispatch.
	var c2 struct{ ID string `json:"id"` }
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M02", "qty": 1}},
	}, &c2); code != 200 {
		t.Fatalf("F06 expected 200, got %d", code)
	}
	o2ID := c2.ID
	var o2 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+o2ID, nil, &o2); code != 200 || o2.StoreID != "S02" || o2.TotalCents != 1500 || o2.Status != "pending" {
		t.Fatalf("F06 unexpected O2: code=%d order=%+v", code, o2)
	}

	// F07: View own pending orders -> O1 and O2.
	var myPending []testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders?status=pending", nil, &myPending); code != 200 || len(myPending) != 2 {
		t.Fatalf("F07 expected 2 pending orders, got code=%d len=%d", code, len(myPending))
	}

	// F08 & F09: Admin login jia001 and update phone 13900000002.
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")
	if code := doJSON(t, admin, http.MethodPatch, srv.URL+"/api/me", map[string]string{
		"display_name": "Laoshi Jia", "phone": "13900000002",
	}, &prof); code != 200 || prof.Phone != "13900000002" {
		t.Fatalf("F09 admin phone failed: code=%d user=%+v", code, prof)
	}

	// F10 & F11: Add temporary courier D02 (Xuesheng Zhen) and delete D02; D01 unchanged.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/couriers", map[string]string{
		"id": "D02", "name": "Xuesheng Zhen",
	}, nil); code != 200 {
		t.Fatalf("F10 add D02 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/couriers/D02", nil, nil); code != 200 {
		t.Fatalf("F11 delete D02 expected 200, got %d", code)
	}

	// F12, F13, F14, F15: Add S_TMP, rename to "Test Canteen Revised", view S_TMP, delete S_TMP.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/stores", map[string]string{
		"id": "S_TMP", "name": "Test Canteen",
	}, nil); code != 200 {
		t.Fatalf("F12 add S_TMP expected 200, got %d", code)
	}
	var updatedStore struct{ ID, Name string }
	if code := doJSON(t, admin, http.MethodPatch, srv.URL+"/api/stores/S_TMP", map[string]string{
		"name": "Test Canteen Revised",
	}, &updatedStore); code != 200 || updatedStore.ID != "S_TMP" || updatedStore.Name != "Test Canteen Revised" {
		t.Fatalf("F13 update S_TMP failed: code=%d store=%+v", code, updatedStore)
	}
	var viewedStore struct{ ID, Name string }
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/stores/S_TMP", nil, &viewedStore); code != 200 || viewedStore.ID != "S_TMP" || viewedStore.Name != "Test Canteen Revised" {
		t.Fatalf("F14 view S_TMP failed: code=%d store=%+v", code, viewedStore)
	}
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/stores/S_TMP", nil, nil); code != 200 {
		t.Fatalf("F15 delete S_TMP expected 200, got %d", code)
	}

	// F16: Admin view awaiting dispatch -> O1 and O2.
	var adminPending []testOrder
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders?status=pending", nil, &adminPending); code != 200 || len(adminPending) != 2 {
		t.Fatalf("F16 expected 2 pending orders, got code=%d len=%d", code, len(adminPending))
	}

	// F17 & F18: Assign D01 to O1 and dispatch O1 from K01 (3 portions).
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/assign", map[string]string{"courier": "D01"}, nil); code != 200 {
		t.Fatalf("F17 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/dispatch", map[string]any{
		"lines": map[string]map[string]int{"M01": {"K01": 3}},
	}, nil); code != 200 {
		t.Fatalf("F18 expected 200, got %d", code)
	}

	// F19 & F20: Assign same courier D01 to O2 and dispatch O2 from K02 (1 portion).
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o2ID+"/assign", map[string]string{"courier": "D01"}, nil); code != 200 {
		t.Fatalf("F19 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o2ID+"/dispatch", map[string]any{
		"lines": map[string]map[string]int{"M02": {"K02": 1}},
	}, nil); code != 200 {
		t.Fatalf("F20 expected 200, got %d", code)
	}

	// F21: Student views In delivery -> O1 and O2.
	var inDelivery []testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders?status=delivery", nil, &inDelivery); code != 200 || len(inDelivery) != 2 {
		t.Fatalf("F21 expected 2 in-delivery orders, got code=%d len=%d", code, len(inDelivery))
	}

	// F22, F23, F24: Student confirms receipt of O1 and O2 -> both Completed.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/receive", map[string]any{}, nil); code != 200 {
		t.Fatalf("F22 expected 200, got %d", code)
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+o2ID+"/receive", map[string]any{}, nil); code != 200 {
		t.Fatalf("F23 expected 200, got %d", code)
	}
	var completed []testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders?status=completed", nil, &completed); code != 200 || len(completed) != 2 {
		t.Fatalf("F24 expected 2 completed orders, got code=%d len=%d", code, len(completed))
	}

	// F25: Admin views Awaiting dispatch -> empty list.
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders?status=pending", nil, &adminPending); code != 200 || len(adminPending) != 0 {
		t.Fatalf("F25 expected 0 pending orders, got code=%d len=%d", code, len(adminPending))
	}
}

// Every Part B case starts from its own seeded database and authenticated session.
func newExampleBoundary(t *testing.T, username, password, givenOrderSQL string) (*sql.DB, *httptest.Server, *http.Client) {
	t.Helper()
	db, srv := newExampleServer(t)
	if _, err := db.Exec(`INSERT INTO account (username, display_name, role, password_hash)
		VALUES ('zhen001', 'Xuesheng Zhen', 'student', crypt('Zhen12345', gen_salt('bf')))`); err != nil {
		t.Fatal(err)
	}
	if givenOrderSQL != "" {
		if _, err := db.Exec(givenOrderSQL); err != nil {
			t.Fatalf("prepare example order: %v", err)
		}
	}
	client := newTestClient(t)
	loginAs(t, client, srv.URL, username, password)
	return db, srv, client
}

const pendingExampleOrder = `
	INSERT INTO food_order (id, buyer, store_id) VALUES ('O2', 'zhen001', 'S02');
	INSERT INTO order_line (order_id, item_id, qty, unit_cents) VALUES ('O2', 'M02', 1, 1500);`

func assertStoredExampleOrder(t *testing.T, db *sql.DB, id, wantStatus string, wantCourier sql.NullString, wantItem string, wantQty, wantTotal int) {
	t.Helper()
	var status, item string
	var courier sql.NullString
	var qty, total, lineCount int
	err := db.QueryRow(`
		SELECT o.status, o.courier_id, l.item_id, l.qty, l.qty * l.unit_cents, count(*) OVER ()
		FROM food_order o JOIN order_line l ON l.order_id = o.id WHERE o.id = $1`, id).
		Scan(&status, &courier, &item, &qty, &total, &lineCount)
	if err != nil {
		t.Fatalf("read stored order %s: %v", id, err)
	}
	if status != wantStatus || lineCount != 1 || item != wantItem || qty != wantQty || total != wantTotal {
		t.Errorf("order %s: got status=%s lines=%d item=%s qty=%d total=%d; want %s, 1, %s, %d, %d",
			id, status, lineCount, item, qty, total, wantStatus, wantItem, wantQty, wantTotal)
	}
	if courier != wantCourier {
		t.Errorf("order %s: stored courier %+v, want %+v", id, courier, wantCourier)
	}
}

func testExampleZeroQuantity(t *testing.T) {
	db, srv, student := newExampleBoundary(t, "zhen001", "Zhen12345", "")
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M01", "qty": 0}},
	}, nil); code != http.StatusBadRequest {
		t.Fatalf("zero quantity: expected 400, got %d", code)
	}
	var headers, lines int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM food_order), (SELECT count(*) FROM order_line)`).Scan(&headers, &lines); err != nil {
		t.Fatal(err)
	}
	if headers != 0 || lines != 0 {
		t.Fatalf("rejected order left %d headers and %d lines", headers, lines)
	}
}

func testExampleEditDispatched(t *testing.T) {
	db, srv, student := newExampleBoundary(t, "zhen001", "Zhen12345", `
		INSERT INTO food_order (id, buyer, store_id, status, courier_id) VALUES ('O1', 'zhen001', 'S01', 'delivery', 'D01');
		INSERT INTO order_line (order_id, item_id, qty, unit_cents) VALUES ('O1', 'M01', 3, 1200);
		INSERT INTO serving (line_id, batch_id, qty) SELECT id, 'K01', 3 FROM order_line WHERE order_id = 'O1';`)
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O1/edit", map[string]any{
		"items": []map[string]any{{"item": "M01", "qty": 4}},
	}, nil); code != http.StatusConflict {
		t.Fatalf("edit dispatched order: expected 409, got %d", code)
	}
	assertStoredExampleOrder(t, db, "O1", "delivery", sql.NullString{String: "D01", Valid: true}, "M01", 3, 3600)
}

func testExampleEarlyReceipt(t *testing.T) {
	db, srv, student := newExampleBoundary(t, "zhen001", "Zhen12345", pendingExampleOrder)
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O2/receive", map[string]any{}, nil); code != http.StatusConflict {
		t.Fatalf("early receipt: expected 409, got %d", code)
	}
	assertStoredExampleOrder(t, db, "O2", "pending", sql.NullString{}, "M02", 1, 1500)
}

func testExampleUnknownCourier(t *testing.T) {
	db, srv, admin := newExampleBoundary(t, "jia001", "Jia12345", pendingExampleOrder)
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O2/assign", map[string]string{"courier": "D999"}, nil); code != http.StatusNotFound {
		t.Fatalf("unknown courier: expected 404, got %d", code)
	}
	assertStoredExampleOrder(t, db, "O2", "pending", sql.NullString{}, "M02", 1, 1500)
}
