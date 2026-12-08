package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

// TestExampleSetF01ToF25AndBoundaries verifies the complete CSC3170 Example Set
// (pages 6-7: F01-F25 standard workflow and F-E1-F-E4 boundary cases) from db/seeds/example.sql.
func TestExampleSetF01ToF25AndBoundaries(t *testing.T) {
	db := openTestDB(t)
	resetWithSQLFiles(t, db,
		filepath.Join("..", "db", "01_schema.sql"),
		filepath.Join("..", "db", "seeds", "example.sql"),
	)

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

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

	// F-E1: Place zero-quantity order -> rejected (400), no order created.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders", map[string]any{
		"items": []map[string]any{{"item": "M01", "qty": 0}},
	}, nil); code != 400 {
		t.Fatalf("F-E1 expected 400, got %d", code)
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

	// F-E3: Confirm receipt before dispatch on O2 -> rejected (409).
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+o2ID+"/receive", map[string]any{}, nil); code != 409 {
		t.Fatalf("F-E3 expected 409, got %d", code)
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

	// F-E4: Assign nonexistent courier D999 to O2 -> 404, courier remains nil.
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/orders/"+o2ID+"/assign", map[string]string{"courier": "D999"}, nil); code != 404 {
		t.Fatalf("F-E4 expected 404, got %d", code)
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

	// F-E2: Edit dispatched O1 to qty 4 -> rejected (409), O1 remains qty 3 / CNY 36.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/orders/"+o1ID+"/edit", map[string]any{
		"items": []map[string]any{{"item": "M01", "qty": 4}},
	}, nil); code != 409 {
		t.Fatalf("F-E2 expected 409, got %d", code)
	}
	if code := doJSON(t, student, http.MethodGet, srv.URL+"/api/orders/"+o1ID, nil, &o1); code != 200 || o1.TotalCents != 3600 || o1.Lines[0].Qty != 3 {
		t.Fatalf("F-E2 mutated O1: %+v", o1)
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
