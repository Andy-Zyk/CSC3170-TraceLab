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

type testOrderLine struct {
	LineID         int64  `json:"line_id"`
	Item           string `json:"item"`
	Dish           string `json:"dish"`
	Qty            int    `json:"qty"`
	UnitCents      int    `json:"unit_cents"`
	LineTotalCents int64  `json:"line_total_cents"`
	Sources        []struct {
		Batch string   `json:"batch"`
		Qty   int      `json:"qty"`
		Lots  []string `json:"lots"`
	} `json:"sources"`
}

type testOrder struct {
	ID          string          `json:"id"`
	Buyer       string          `json:"buyer"`
	Status      string          `json:"status"`
	CourierID   *string         `json:"courier_id"`
	CourierName *string         `json:"courier_name"`
	StoreID     string          `json:"store_id"`
	Store       string          `json:"store"`
	TotalCents  int64           `json:"total_cents"`
	Lines       []testOrderLine `json:"lines"`
}

type testTraceHit struct {
	OrderID    string `json:"order_id"`
	Status     string `json:"status"`
	Dish       string `json:"dish"`
	TotalCents int64  `json:"total_cents"`
	Portions   int    `json:"portions"`
	Paths      []struct {
		Batch string `json:"batch"`
		Item  string `json:"item"`
		Dish  string `json:"dish"`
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

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	student := newTestClient(t)
	admin := newTestClient(t)

	// F-U1 & F-U2
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")
	var orders []testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders", nil, &orders); code != 200 || len(orders) != 2 {
		t.Fatalf("F-U2 expected 200 & 2 orders, got code=%d len=%d", code, len(orders))
	}

	var o501 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 {
		t.Fatalf("GET O501 status=%d", code)
	}
	if o501.Status != "delivery" || o501.TotalCents != 1600 || len(o501.Lines) != 1 || o501.Lines[0].Qty != 1 || len(o501.Lines[0].Sources) != 1 {
		t.Fatalf("unexpected O501: %+v", o501)
	}

	// F-U3* & F-U4
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O501/edit", map[string]int{"qty": 2}, nil); code != 409 {
		t.Fatalf("F-U3* expected 409, got %d", code)
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O502/receive", map[string]any{}, nil); code != 409 {
		t.Fatalf("F-U4 expected 409, got %d", code)
	}

	// F-U5*
	var created struct{ ID string `json:"id"` }
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 2}},
	}, &created); code != 200 || created.ID == "" {
		t.Fatalf("F-U5* expected 200, got code=%d id=%s", code, created.ID)
	}
	o1ID := created.ID

	// F-U6 & F-A1..F-A6*
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O501/receive", map[string]any{}, nil); code != 200 {
		t.Fatalf("F-U6 expected 200, got %d", code)
	}
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/assign", map[string]string{"courier": "D99"}, nil); code != 404 {
		t.Fatalf("F-A3 expected 404, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
		t.Fatalf("F-A4 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/dispatch", map[string]any{
		"lines": map[string]map[string]int{"M11": {"K31": 1, "K32": 1}},
	}, nil); code != 200 {
		t.Fatalf("F-A5 expected 200, got %d", code)
	}

	var o1 testOrder
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 {
		t.Fatalf("F-A6* status=%d", code)
	}
	if o1.TotalCents != 3200 || len(o1.Lines) != 1 || len(o1.Lines[0].Sources) != 2 {
		t.Fatalf("F-A6* unexpected detail: %+v", o1)
	}

	var hits []testTraceHit
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/trace/L17", nil, &hits); code != 200 {
		t.Fatalf("trace L17 status=%d", code)
	}
	if len(hits) != 1 || hits[0].OrderID != o1ID || hits[0].Portions != 2 || hits[0].TotalCents != 3200 || len(hits[0].Paths) != 2 {
		t.Fatalf("unexpected L17 trace result: %+v", hits)
	}
}

func TestMultiItemOrderEditAndDispatch(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)
	t.Cleanup(func() { resetDemoDB(t, db) })

	// Add a second dish M13 at S11 + its own batch K34 / lot L21.
	if _, err := db.Exec(`
		INSERT INTO menu_item (id, store_id, name, price_cents) VALUES ('M13', 'S11', 'Braised Egg', 400);
		INSERT INTO ingredient_lot (id, name, supplier_label) VALUES ('L21', 'Free-Range Eggs', 'EggFarm Lot-21');
		INSERT INTO kitchen_batch (id, item_id, produced) VALUES ('K34', 'M13', 5);
		INSERT INTO batch_input (batch_id, lot_id) VALUES ('K34', 'L21');
	`); err != nil {
		t.Fatalf("seed M13: %v", err)
	}

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	student := newTestClient(t)
	admin := newTestClient(t)
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")

	// Cross-store order (S11 M11 + S12 M12) must be rejected with 400.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 1}, {"item": "M12", "qty": 1}},
	}, nil); code != 400 {
		t.Fatalf("cross-store order expected 400, got %d", code)
	}

	// Place single-item order M11 x 1 at S11 (1600 cents).
	var created struct{ ID string `json:"id"` }
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 1}},
	}, &created); code != 200 {
		t.Fatalf("create order expected 200, got %d", code)
	}
	oid := created.ID

	// Change M11 price to 2000 and M13 price to 500; edit pending order to M11 x 2 + M13 x 1.
	// M11 must retain its original unit_cents=1600, while newly added M13 uses current price=500.
	if _, err := db.Exec(`UPDATE menu_item SET price_cents = 2000 WHERE id = 'M11'; UPDATE menu_item SET price_cents = 500 WHERE id = 'M13';`); err != nil {
		t.Fatalf("update menu prices: %v", err)
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+oid+"/edit", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 2}, {"item": "M13", "qty": 1}},
	}, nil); code != 200 {
		t.Fatalf("multi-item edit expected 200, got %d", code)
	}

	// Adding cross-store item M12 on edit must be rejected with 400.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+oid+"/edit", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 2}, {"item": "M12", "qty": 1}},
	}, nil); code != 400 {
		t.Fatalf("cross-store edit expected 400, got %d", code)
	}

	var detail testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+oid, nil, &detail); code != 200 {
		t.Fatalf("GET order status=%d", code)
	}
	// Expected total: 2 * 1600 + 1 * 500 = 3700 cents.
	if detail.TotalCents != 3700 || len(detail.Lines) != 2 {
		t.Fatalf("expected total=3700 & 2 lines, got %+v", detail)
	}

	// Assign D11 and dispatch both lines (M11 from K31+K32, M13 from K34) in a single transaction.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+oid+"/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
		t.Fatalf("assign expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+oid+"/dispatch", map[string]any{
		"lines": map[string]map[string]int{
			"M11": {"K31": 1, "K32": 1},
			"M13": {"K34": 1},
		},
	}, nil); code != 200 {
		t.Fatalf("multi-line dispatch expected 200, got %d", code)
	}

	// Trace L17: must show 1 order, 2 affected portions (only M11), 2 paths, and order total 3700 (no double-counting!).
	var hits []testTraceHit
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/trace/L17", nil, &hits); code != 200 {
		t.Fatalf("trace L17 status=%d", code)
	}
	if len(hits) != 1 || hits[0].OrderID != oid || hits[0].Portions != 2 || hits[0].TotalCents != 3700 || len(hits[0].Paths) != 2 {
		t.Fatalf("unexpected L17 multi-item trace: %+v", hits)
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

	var orderIDs [2]string
	for i := 0; i < 2; i++ {
		var created struct{ ID string `json:"id"` }
		if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": 1}, &created); code != 200 {
			t.Fatalf("create order %d: status=%d", i, code)
		}
		orderIDs[i] = created.ID
		if code := doJSON(t, admin1, http.MethodPost, srv.URL+"/api/orders/"+created.ID+"/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
			t.Fatalf("assign order %s: status=%d", created.ID, code)
		}
	}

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
				"lines": map[string]map[string]int{"M11": {"K31": 1}},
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
}
