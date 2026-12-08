package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type testOrder struct {
	ID          string  `json:"id"`
	Buyer       string  `json:"buyer"`
	Status      string  `json:"status"`
	CourierID   *string `json:"courier_id"`
	CourierName *string `json:"courier_name"`
	StoreID     string  `json:"store_id"`
	Store       string  `json:"store"`
	Item        string  `json:"item"`
	Dish        string  `json:"dish"`
	Qty         int     `json:"qty"`
	UnitCents   int     `json:"unit_cents"`
	TotalCents  int64   `json:"total_cents"`
	Sources     []struct {
		Batch string   `json:"batch"`
		Qty   int      `json:"qty"`
		Lots  []string `json:"lots"`
	} `json:"sources"`
}

type testTraceHit struct {
	OrderID    string `json:"order_id"`
	Status     string `json:"status"`
	Dish       string `json:"dish"`
	TotalCents int64  `json:"total_cents"`
	Portions   int    `json:"portions"`
	Paths      []struct {
		Batch string `json:"batch"`
		Qty   int    `json:"qty"`
	} `json:"paths"`
}

type testBatch struct {
	ID        string `json:"id"`
	ItemID    string `json:"item_id"`
	Remaining int    `json:"remaining"`
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://tracelab:local_tracelab@127.0.0.1:15432/tracelab?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		t.Skipf("skipping integration test (database unreachable at %s): %v", dsn, err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func resetDemoDB(t *testing.T, db *sql.DB) {
	t.Helper()
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	for _, name := range []string{"01_schema.sql", "02_seed.sql"} {
		sqlBytes, err := os.ReadFile(filepath.Join("..", "db", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if _, err := db.Exec(string(sqlBytes)); err != nil {
			t.Fatalf("exec %s: %v", name, err)
		}
	}
}

func newTestClient(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return &http.Client{Jar: jar}
}

func doJSON(t *testing.T, client *http.Client, method, url string, payload any, out any) int {
	t.Helper()
	var body *bytes.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode response from %s %s (status %d): %v", method, url, resp.StatusCode, err)
		}
	}
	return resp.StatusCode
}

func loginAs(t *testing.T, client *http.Client, baseURL, username, password string) {
	t.Helper()
	var u user
	code := doJSON(t, client, http.MethodPost, baseURL+"/api/login", map[string]string{
		"username": username,
		"password": password,
	}, &u)
	if code != http.StatusOK || u.ID != username {
		t.Fatalf("login %s failed: status=%d user=%+v", username, code, u)
	}
}

func TestOfficialTestSetAndTraceability(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)
	t.Cleanup(func() { resetDemoDB(t, db) })

	a := &app{db: db, logSQL: os.Getenv("TRACELAB_LOG_SQL") == "1"}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	student := newTestClient(t)
	admin := newTestClient(t)

	// F-U1 & F-U2: Student login and list seeded orders.
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")
	var orders []testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders", nil, &orders); code != 200 {
		t.Fatalf("F-U2 status=%d", code)
	}
	if len(orders) != 2 {
		t.Fatalf("F-U2 expected 2 orders, got %d", len(orders))
	}

	var o501 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 {
		t.Fatalf("GET O501 status=%d", code)
	}
	if o501.Status != "delivery" || o501.Qty != 1 || o501.TotalCents != 1600 || len(o501.Sources) != 1 || o501.Sources[0].Batch != "K30" {
		t.Fatalf("unexpected O501: %+v", o501)
	}

	var o502 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O502", nil, &o502); code != 200 {
		t.Fatalf("GET O502 status=%d", code)
	}
	if o502.Status != "pending" || o502.Qty != 1 || o502.TotalCents != 1800 || o502.CourierID != nil || len(o502.Sources) != 0 {
		t.Fatalf("unexpected O502: %+v", o502)
	}

	// F-U3*: Reject editing O501 (In delivery) and verify unchanged.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O501/edit", map[string]int{"qty": 2}, nil); code != 409 {
		t.Fatalf("F-U3* expected 409, got %d", code)
	}
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 || o501.Qty != 1 || o501.TotalCents != 1600 {
		t.Fatalf("F-U3* mutated O501: code=%d order=%+v", code, o501)
	}

	// F-U4: Reject early receipt confirmation on O502 (Awaiting dispatch).
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O502/receive", map[string]any{}, nil); code != 409 {
		t.Fatalf("F-U4 expected 409, got %d", code)
	}

	// F-U5*: Place order M11 x 2 at S11 -> O1 (O503), total CNY 32.00.
	var created struct {
		ID string `json:"id"`
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": 2}, &created); code != 200 {
		t.Fatalf("F-U5* expected 200, got %d", code)
	}
	o1ID := created.ID
	if o1ID == "" {
		t.Fatalf("F-U5* returned empty order id")
	}
	var o1 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 {
		t.Fatalf("GET %s status=%d", o1ID, code)
	}
	if o1.StoreID != "S11" || o1.Item != "M11" || o1.Qty != 2 || o1.UnitCents != 1600 || o1.TotalCents != 3200 || o1.Status != "pending" {
		t.Fatalf("F-U5* unexpected order: %+v", o1)
	}

	// F-U6 & F-U7: Confirm receipt of O501 and verify statuses.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O501/receive", map[string]any{}, nil); code != 200 {
		t.Fatalf("F-U6 expected 200, got %d", code)
	}
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 || o501.Status != "completed" {
		t.Fatalf("F-U7 expected O501 completed, got %+v", o501)
	}

	// F-A1 & F-A2: Admin login and filter awaiting-dispatch orders.
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")
	var pending []testOrder
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders?status=pending", nil, &pending); code != 200 {
		t.Fatalf("F-A2 status=%d", code)
	}
	if len(pending) != 2 {
		t.Fatalf("F-A2 expected 2 pending orders (O502 and %s), got %d", o1ID, len(pending))
	}

	// F-A3: Assign non-existent courier D99 -> 404, courier remains NULL.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/assign", map[string]string{"courier": "D99"}, nil); code != 404 {
		t.Fatalf("F-A3 expected 404, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 || o1.CourierID != nil {
		t.Fatalf("F-A3 courier should remain nil, got %+v", o1)
	}

	// F-A4: Assign courier D11 -> 200, status remains pending.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
		t.Fatalf("F-A4 expected 200, got %d", code)
	}

	// F-A5: Dispatch O1 with K31 x 1 and K32 x 1.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/dispatch", map[string]any{
		"batches": map[string]int{"K31": 1, "K32": 1},
	}, nil); code != 200 {
		t.Fatalf("F-A5 expected 200, got %d", code)
	}

	// Verify K31 and K32 no longer appear in available batches.
	var batches []testBatch
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/batches", nil, &batches); code != 200 {
		t.Fatalf("GET /api/batches status=%d", code)
	}
	for _, b := range batches {
		if b.ID == "K31" || b.ID == "K32" {
			t.Fatalf("expected K31/K32 to be exhausted, still saw %+v", b)
		}
	}

	// F-A6*: Inspect O1 detail; verify total stays 3200 despite 2 batches.
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 {
		t.Fatalf("F-A6* status=%d", code)
	}
	if o1.Status != "delivery" || o1.CourierID == nil || *o1.CourierID != "D11" || o1.TotalCents != 3200 || len(o1.Sources) != 2 {
		t.Fatalf("F-A6* unexpected detail: %+v", o1)
	}

	// Traceability checks: L17, L18, and unused L99.
	var hits []testTraceHit
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/trace/L17", nil, &hits); code != 200 {
		t.Fatalf("trace L17 status=%d", code)
	}
	if len(hits) != 1 || hits[0].OrderID != o1ID || hits[0].Portions != 2 || hits[0].TotalCents != 3200 || len(hits[0].Paths) != 2 {
		t.Fatalf("unexpected L17 trace result: %+v", hits)
	}

	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/trace/L18", nil, &hits); code != 200 {
		t.Fatalf("trace L18 status=%d", code)
	}
	if len(hits) != 1 || hits[0].OrderID != "O501" || hits[0].Portions != 1 || hits[0].TotalCents != 1600 || len(hits[0].Paths) != 1 {
		t.Fatalf("unexpected L18 trace result: %+v", hits)
	}

	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/trace/L99", nil, &hits); code != 200 || len(hits) != 0 {
		t.Fatalf("expected 0 hits for unused lot L99, code=%d hits=%+v", code, hits)
	}
}

func TestRBACAndValidationBoundaries(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)
	t.Cleanup(func() { resetDemoDB(t, db) })

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	anon := newTestClient(t)
	student := newTestClient(t)
	admin := newTestClient(t)

	// Unauthenticated requests -> 401.
	if code := doJSON(t, anon, http.MethodGet, srv.URL+"/api/me", nil, nil); code != 401 {
		t.Fatalf("anon /api/me expected 401, got %d", code)
	}
	if code := doJSON(t, anon, http.MethodPost, srv.URL+"/api/login", map[string]string{
		"username": "zhen001", "password": "wrong",
	}, nil); code != 401 {
		t.Fatalf("wrong password expected 401, got %d", code)
	}

	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")

	// RBAC: student cannot call admin endpoints; admin cannot call student endpoints.
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/batches", nil, nil); code != 403 {
		t.Fatalf("student /api/batches expected 403, got %d", code)
	}
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/trace/L17", nil, nil); code != 403 {
		t.Fatalf("student /api/trace expected 403, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": 1}, nil); code != 403 {
		t.Fatalf("admin POST /api/orders expected 403, got %d", code)
	}

	// Input validation.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": 0}, nil); code != 400 {
		t.Fatalf("qty=0 expected 400, got %d", code)
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": -3}, nil); code != 400 {
		t.Fatalf("qty=-3 expected 400, got %d", code)
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M99", "qty": 1}, nil); code != 404 {
		t.Fatalf("unknown item expected 404, got %d", code)
	}

	// Edit pending order O502 and verify price snapshot integrity when menu price changes.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O502/edit", map[string]int{"qty": 3}, nil); code != 200 {
		t.Fatalf("edit O502 expected 200, got %d", code)
	}
	if _, err := db.Exec(`UPDATE menu_item SET price_cents = 2500 WHERE id = 'M12'`); err != nil {
		t.Fatalf("update menu price: %v", err)
	}
	var o502 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O502", nil, &o502); code != 200 {
		t.Fatalf("GET O502 status=%d", code)
	}
	if o502.Qty != 3 || o502.UnitCents != 1800 || o502.TotalCents != 5400 {
		t.Fatalf("historical unit_cents should remain 1800, got %+v", o502)
	}

	// Dispatch without courier -> 409.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/dispatch", map[string]any{
		"batches": map[string]int{"K33": 3},
	}, nil); code != 409 {
		t.Fatalf("dispatch without courier expected 409, got %d", code)
	}

	// Assign D11, then reject wrong-dish batch K31 and mismatched sum.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
		t.Fatalf("assign O502 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/dispatch", map[string]any{
		"batches": map[string]int{"K31": 1},
	}, nil); code != 400 {
		t.Fatalf("wrong-dish batch expected 400, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/dispatch", map[string]any{
		"batches": map[string]int{"K33": 2},
	}, nil); code != 400 {
		t.Fatalf("mismatched portion sum expected 400, got %d", code)
	}

	// Multi-lot batch non-double-counting check on O501 (add a second lot to K30).
	if _, err := db.Exec(`INSERT INTO ingredient_lot(id, name, supplier_label) VALUES ('L20', 'Broth', 'TestLot-20'); INSERT INTO batch_input(batch_id, lot_id) VALUES ('K30', 'L20');`); err != nil {
		t.Fatalf("add second lot to K30: %v", err)
	}
	var o501 testOrder
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 {
		t.Fatalf("GET O501 status=%d", code)
	}
	if o501.TotalCents != 1600 || len(o501.Sources) != 1 || o501.Sources[0].Qty != 1 || len(o501.Sources[0].Lots) != 2 {
		t.Fatalf("multi-lot batch must not double count portions or total: %+v", o501)
	}
}

func TestConcurrentDispatchLastPortion(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)
	t.Cleanup(func() { resetDemoDB(t, db) })

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	student := newTestClient(t)
	admin1 := newTestClient(t)
	admin2 := newTestClient(t)
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")
	loginAs(t, admin1, srv.URL, "jia001", "Jia12345")
	loginAs(t, admin2, srv.URL, "jia001", "Jia12345")

	// Create two 1-portion orders for M11 and assign D11 to both.
	var orderIDs [2]string
	for i := 0; i < 2; i++ {
		var created struct {
			ID string `json:"id"`
		}
		if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": 1}, &created); code != 200 {
			t.Fatalf("create order %d: status=%d", i, code)
		}
		orderIDs[i] = created.ID
		if code := doJSON(t, admin1, http.MethodPost, srv.URL+"/api/orders/"+created.ID+"/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
			t.Fatalf("assign order %s: status=%d", created.ID, code)
		}
	}

	// Both admins simultaneously try to dispatch the last 1 portion of K31.
	start := make(chan struct{})
	var wg sync.WaitGroup
	codes := make([]int, 2)
	clients := []*http.Client{admin1, admin2}

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			codes[idx] = doJSON(t, clients[idx], http.MethodPost, srv.URL+"/api/orders/"+orderIDs[idx]+"/dispatch", map[string]any{
				"batches": map[string]int{"K31": 1},
			}, nil)
		}(i)
	}
	close(start)
	wg.Wait()

	okCount, conflictCount := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusOK:
			okCount++
		case http.StatusConflict:
			conflictCount++
		default:
			t.Fatalf("unexpected concurrent dispatch status: %v", codes)
		}
	}
	if okCount != 1 || conflictCount != 1 {
		t.Fatalf("expected exactly one 200 and one 409, got %v", codes)
	}

	var remaining int
	if err := db.QueryRow(`SELECT remaining FROM available_batch WHERE id = 'K31'`).Scan(&remaining); err != nil {
		t.Fatalf("query remaining: %v", err)
	}
	if remaining != 0 {
		t.Fatalf("expected K31 remaining=0, got %d", remaining)
	}
}
