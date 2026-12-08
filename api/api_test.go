package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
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

var testDBSeq atomic.Uint64

func replaceDBName(dsn, dbName string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		return "", err
	}
	u.Path = "/" + dbName
	return u.String(), nil
}

// openTestDB creates an isolated temporary PostgreSQL database (tracelab_test_*)
// so running `go test` never touches or wipes the application's live `tracelab` database.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	baseDSN := os.Getenv("TEST_DATABASE_URL")
	if baseDSN == "" {
		baseDSN = os.Getenv("DATABASE_URL")
	}
	if baseDSN == "" {
		baseDSN = "postgres://tracelab:local_tracelab@127.0.0.1:15432/tracelab?sslmode=disable"
	}

	adminDSN, err := replaceDBName(baseDSN, "postgres")
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	adminDB, err := sql.Open("postgres", adminDSN)
	if err != nil {
		t.Fatalf("open admin db: %v", err)
	}
	if err := adminDB.Ping(); err != nil {
		adminDB.Close()
		t.Skipf("skipping integration test (database unreachable at %s): %v", adminDSN, err)
	}

	tempName := fmt.Sprintf("tracelab_test_%d_%d", os.Getpid(), testDBSeq.Add(1))
	if _, err := adminDB.Exec(`CREATE DATABASE ` + tempName); err != nil {
		adminDB.Close()
		t.Fatalf("create temp test db %s: %v", tempName, err)
	}

	tempDSN, err := replaceDBName(baseDSN, tempName)
	if err != nil {
		_, _ = adminDB.Exec(`DROP DATABASE IF EXISTS ` + tempName + ` WITH (FORCE)`)
		adminDB.Close()
		t.Fatalf("build temp dsn: %v", err)
	}
	db, err := sql.Open("postgres", tempDSN)
	if err != nil {
		_, _ = adminDB.Exec(`DROP DATABASE IF EXISTS ` + tempName + ` WITH (FORCE)`)
		adminDB.Close()
		t.Fatalf("open temp test db: %v", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		_, _ = adminDB.Exec(`DROP DATABASE IF EXISTS ` + tempName + ` WITH (FORCE)`)
		adminDB.Close()
		t.Fatalf("ping temp test db: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
		_, _ = adminDB.Exec(`DROP DATABASE IF EXISTS ` + tempName + ` WITH (FORCE)`)
		adminDB.Close()
	})
	return db
}

func assertIsolatedTestDB(t *testing.T, db *sql.DB) {
	t.Helper()
	var current string
	if err := db.QueryRow(`SELECT current_database()`).Scan(&current); err != nil {
		t.Fatalf("check current_database(): %v", err)
	}
	if !strings.HasPrefix(current, "tracelab_test_") {
		t.Fatalf("refusing destructive reset on non-test database %q", current)
	}
}

func resetWithSQLFiles(t *testing.T, db *sql.DB, files ...string) {
	t.Helper()
	assertIsolatedTestDB(t, db)
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	for _, f := range files {
		sqlBytes, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if _, err := db.Exec(string(sqlBytes)); err != nil {
			t.Fatalf("exec %s: %v", f, err)
		}
	}
}

func resetDemoDB(t *testing.T, db *sql.DB) {
	t.Helper()
	resetWithSQLFiles(t, db,
		filepath.Join("..", "db", "01_schema.sql"),
		filepath.Join("..", "db", "02_seed.sql"),
	)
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

func assertOrderStatuses(t *testing.T, step string, client *http.Client, url string, want map[string]string) {
	t.Helper()
	var orders []testOrder
	if code := doJSON(t, client, http.MethodGet, url, nil, &orders); code != http.StatusOK {
		t.Fatalf("%s: GET %s returned %d", step, url, code)
	}
	got := make(map[string]string, len(orders))
	for _, order := range orders {
		got[order.ID] = order.Status
	}
	if len(orders) != len(want) || !maps.Equal(got, want) {
		t.Fatalf("%s: got %d rows with statuses %v, want %v", step, len(orders), got, want)
	}
}

func TestOfficialTestSetAndTraceability(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)

	a := &app{db: db, logSQL: os.Getenv("TRACELAB_LOG_SQL") == "1"}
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

	// F-U6 & F-U7: confirm O501, then re-read all orders as the student.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/O501/receive", map[string]any{}, nil); code != 200 {
		t.Fatalf("F-U6 expected 200, got %d", code)
	}
	assertOrderStatuses(t, "F-U7", student, srv.URL+"/api/orders", map[string]string{
		"O501": "completed", "O502": "pending", o1ID: "pending",
	})

	// F-A1 & F-A2: sign in separately and filter pending orders before assignment.
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")
	assertOrderStatuses(t, "F-A2", admin, srv.URL+"/api/orders?status=pending", map[string]string{
		"O502": "pending", o1ID: "pending",
	})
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

	// Traceability boundaries: L18 -> O501 (1 portion, 1 path), unused L99 -> 0 orders.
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

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	anon := newTestClient(t)
	student := newTestClient(t)
	otherStudent := newTestClient(t)
	admin := newTestClient(t)

	// Unauthenticated & bad credentials -> 401.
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

	// Register a second student and verify cross-student order isolation -> 404.
	if code := doJSON(t, anon, http.MethodPost, srv.URL+"/api/register", map[string]string{
		"username": "other002", "display_name": "Other Student", "phone": "13800002222", "password": "Other123",
	}, nil); code != 200 {
		t.Fatalf("register other002 expected 200, got %d", code)
	}
	loginAs(t, otherStudent, srv.URL, "other002", "Other123")
	if code := doJSON(t, otherStudent, http.MethodGet, srv.URL+"/api/orders/O501", nil, nil); code != 404 {
		t.Fatalf("cross-student GET O501 expected 404, got %d", code)
	}
	if code := doJSON(t, otherStudent, http.MethodPost, srv.URL+"/api/orders/O502/edit", map[string]int{"qty": 2}, nil); code != 404 {
		t.Fatalf("cross-student edit O502 expected 404, got %d", code)
	}

	// RBAC: student cannot access admin endpoints; admin cannot place/edit/receive orders.
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/batches", nil, nil); code != 403 {
		t.Fatalf("student /api/batches expected 403, got %d", code)
	}
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/trace/L17", nil, nil); code != 403 {
		t.Fatalf("student /api/trace expected 403, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders", map[string]any{"item": "M11", "qty": 1}, nil); code != 403 {
		t.Fatalf("admin POST /api/orders expected 403, got %d", code)
	}

	// Input validation boundaries.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{"items": []any{}}, nil); code != 400 {
		t.Fatalf("empty items expected 400, got %d", code)
	}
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
	if o502.TotalCents != 5400 || len(o502.Lines) != 1 || o502.Lines[0].Qty != 3 || o502.Lines[0].UnitCents != 1800 {
		t.Fatalf("historical unit_cents should remain 1800, got %+v", o502)
	}

	// Dispatch without courier -> 409.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/dispatch", map[string]any{
		"lines": map[string]map[string]int{"M12": {"K33": 3}},
	}, nil); code != 409 {
		t.Fatalf("dispatch without courier expected 409, got %d", code)
	}

	// Assign D11, then reject wrong-dish batch K31 and mismatched sum.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/assign", map[string]string{"courier": "D11"}, nil); code != 200 {
		t.Fatalf("assign O502 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/dispatch", map[string]any{
		"lines": map[string]map[string]int{"M12": {"K31": 3}},
	}, nil); code != 400 {
		t.Fatalf("wrong-dish batch expected 400, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/O502/dispatch", map[string]any{
		"lines": map[string]map[string]int{"M12": {"K33": 2}},
	}, nil); code != 400 {
		t.Fatalf("mismatched portion sum expected 400, got %d", code)
	}

	// Multi-lot batch non-double-counting check on O501 (add a second lot to K30).
	if _, err := db.Exec(`INSERT INTO ingredient_lot(id, name, supplier_label) VALUES ('L22', 'Broth', 'TestLot-22'); INSERT INTO batch_input(batch_id, lot_id) VALUES ('K30', 'L22');`); err != nil {
		t.Fatalf("add second lot to K30: %v", err)
	}
	var o501 testOrder
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 {
		t.Fatalf("GET O501 status=%d", code)
	}
	if o501.TotalCents != 1600 || len(o501.Lines) != 1 || len(o501.Lines[0].Sources) != 1 || o501.Lines[0].Sources[0].Qty != 1 || len(o501.Lines[0].Sources[0].Lots) != 2 {
		t.Fatalf("multi-lot batch must not double count portions or total: %+v", o501)
	}
}

func TestMultiItemOrderEditAndDispatch(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)

	// M13 (Braised Egg, 400 cents) at S11 and its batch K34 / lot L20 are seeded in 02_seed.sql.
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
