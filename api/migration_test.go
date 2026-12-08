package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPrototypeToMultiItemMigration verifies that an existing prototype volume
// using single-item UNIQUE(order_id) can be migrated non-destructively to
// UNIQUE(order_id, item_id) while preserving all existing orders.
func TestPrototypeToMultiItemMigration(t *testing.T) {
	db := openTestDB(t)
	assertIsolatedTestDB(t, db)
	if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}

	schemaBytes, err := os.ReadFile(filepath.Join("..", "db", "01_schema.sql"))
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}
	// Simulate the legacy prototype schema where order_line had UNIQUE (order_id).
	legacySchema := strings.Replace(string(schemaBytes), "UNIQUE (order_id, item_id)", "UNIQUE (order_id)", 1)
	if _, err := db.Exec(legacySchema); err != nil {
		t.Fatalf("exec legacy schema: %v", err)
	}
	seedBytes, err := os.ReadFile(filepath.Join("..", "db", "02_seed.sql"))
	if err != nil {
		t.Fatalf("read seed: %v", err)
	}
	if _, err := db.Exec(string(seedBytes)); err != nil {
		t.Fatalf("exec seed: %v", err)
	}
	// Add a second dish at S11 so multi-item orders can be tested.
	if _, err := db.Exec(`INSERT INTO menu_item (id, store_id, name, price_cents) VALUES ('M13', 'S11', 'Braised Egg', 400)`); err != nil {
		t.Fatalf("insert M13: %v", err)
	}

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	student := newTestClient(t)
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")

	// Before migration: creating a 2-dish order fails due to legacy UNIQUE(order_id).
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 1}, {"item": "M13", "qty": 1}},
	}, nil); code != 500 {
		t.Fatalf("expected legacy schema to reject 2-dish order with 500, got %d", code)
	}

	// Apply idempotent migration twice to confirm safety and idempotency.
	migBytes, err := os.ReadFile(filepath.Join("..", "db", "migrations", "001_multi_item_order_line.sql"))
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(string(migBytes)); err != nil {
			t.Fatalf("exec migration run %d: %v", i+1, err)
		}
	}

	// Existing prototype orders O501 and O502 must remain intact and readable.
	var o501 testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/O501", nil, &o501); code != 200 || o501.TotalCents != 1600 || len(o501.Lines) != 1 {
		t.Fatalf("existing O501 damaged after migration: code=%d order=%+v", code, o501)
	}

	// After migration: multi-item order succeeds.
	var created struct{ ID string `json:"id"` }
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M11", "qty": 2}, {"item": "M13", "qty": 1}},
	}, &created); code != 200 || created.ID == "" {
		t.Fatalf("multi-item order after migration expected 200, got code=%d", code)
	}
	var detail testOrder
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+created.ID, nil, &detail); code != 200 || detail.TotalCents != 3600 || len(detail.Lines) != 2 {
		t.Fatalf("unexpected migrated multi-item order: code=%d order=%+v", code, detail)
	}
}
