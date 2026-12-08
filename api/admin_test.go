package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRegistrationAndProfileUpdate(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	client := newTestClient(t)

	// Missing required fields -> 400.
	if code := doJSON(t, client, http.MethodPost, srv.URL+"/api/register", map[string]string{
		"username": "newstu", "display_name": "", "password": "secret",
	}, nil); code != 400 {
		t.Fatalf("missing display_name expected 400, got %d", code)
	}

	// Duplicate username -> 409.
	if code := doJSON(t, client, http.MethodPost, srv.URL+"/api/register", map[string]string{
		"username": "zhen001", "display_name": "Dup", "phone": "123", "password": "secret",
	}, nil); code != 409 {
		t.Fatalf("duplicate username expected 409, got %d", code)
	}

	// Valid registration creates student account only.
	var created user
	if code := doJSON(t, client, http.MethodPost, srv.URL+"/api/register", map[string]string{
		"username": "stu002", "display_name": "Alice Lin", "phone": "13800001111", "password": "Password1",
	}, &created); code != 200 {
		t.Fatalf("register expected 200, got %d", code)
	}
	if created.ID != "stu002" || created.Role != "student" || created.Phone != "13800001111" {
		t.Fatalf("unexpected registered user: %+v", created)
	}

	// Login as newly registered student & update profile.
	loginAs(t, client, srv.URL, "stu002", "Password1")
	var updated user
	if code := doJSON(t, client, http.MethodPatch, srv.URL+"/api/me", map[string]string{
		"display_name": "Alice Updated", "phone": "13999998888",
	}, &updated); code != 200 {
		t.Fatalf("PATCH /api/me expected 200, got %d", code)
	}
	if updated.Name != "Alice Updated" || updated.Phone != "13999998888" {
		t.Fatalf("unexpected updated profile: %+v", updated)
	}

	// Verify GET /api/me reflects updated session immediately.
	var me user
	if code := doJSON(t, client, http.MethodGet, srv.URL+"/api/me", nil, &me); code != 200 || me.Name != "Alice Updated" || me.Phone != "13999998888" {
		t.Fatalf("GET /api/me did not reflect updated profile: code=%d me=%+v", code, me)
	}

	// Empty display_name rejected with 400.
	if code := doJSON(t, client, http.MethodPatch, srv.URL+"/api/me", map[string]string{
		"display_name": "   ", "phone": "123",
	}, nil); code != 400 {
		t.Fatalf("empty display_name expected 400, got %d", code)
	}
}

func TestAdminStoreAndCourierCRUD(t *testing.T) {
	db := openTestDB(t)
	resetDemoDB(t, db)

	a := &app{db: db}
	srv := httptest.NewServer(a.routes())
	defer srv.Close()

	student := newTestClient(t)
	admin := newTestClient(t)
	loginAs(t, student, srv.URL, "zhen001", "Zhen12345")
	loginAs(t, admin, srv.URL, "jia001", "Jia12345")

	// Student forbidden from store/courier mutations.
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/stores", map[string]string{"id": "S99", "name": "Temp"}, nil); code != 403 {
		t.Fatalf("student POST /api/stores expected 403, got %d", code)
	}
	if code := doJSON(t, student, http.MethodPost, srv.URL+"/api/couriers", map[string]string{"id": "D90", "name": "Temp"}, nil); code != 403 {
		t.Fatalf("student POST /api/couriers expected 403, got %d", code)
	}

	// Create temporary store S99 and courier D90, then rename S99 (F13) and view it (F14).
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/stores", map[string]string{"id": "S99", "name": "Temp Cafe"}, nil); code != 200 {
		t.Fatalf("create store S99 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/stores", map[string]string{"id": "S99", "name": "Dup"}, nil); code != 409 {
		t.Fatalf("duplicate store S99 expected 409, got %d", code)
	}
	if code := doJSON(t, student, http.MethodPatch, srv.URL+"/api/stores/S99", map[string]string{"name": "Hack"}, nil); code != 403 {
		t.Fatalf("student PATCH /api/stores expected 403, got %d", code)
	}
	var renamed struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if code := doJSON(t, admin, http.MethodPatch, srv.URL+"/api/stores/S99", map[string]string{"name": "Temp Cafe Revised"}, &renamed); code != 200 {
		t.Fatalf("rename store S99 expected 200, got %d", code)
	}
	if renamed.ID != "S99" || renamed.Name != "Temp Cafe Revised" {
		t.Fatalf("unexpected renamed store: %+v", renamed)
	}
	var viewed struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if code := doJSON(t, admin, http.MethodGet, srv.URL+"/api/stores/S99", nil, &viewed); code != 200 || viewed.ID != "S99" || viewed.Name != "Temp Cafe Revised" {
		t.Fatalf("GET /api/stores/S99 mismatch: code=%d store=%+v", code, viewed)
	}
	if code := doJSON(t, admin, http.MethodPost, srv.URL+"/api/couriers", map[string]string{"id": "D90", "name": "Temp Courier"}, nil); code != 200 {
		t.Fatalf("create courier D90 expected 200, got %d", code)
	}

	// Deleting referenced store S11 and courier D11 must be rejected (ON DELETE RESTRICT -> 409).
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/stores/S11", nil, nil); code != 409 {
		t.Fatalf("delete referenced store S11 expected 409, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/couriers/D11", nil, nil); code != 409 {
		t.Fatalf("delete referenced courier D11 expected 409, got %d", code)
	}

	// Deleting unreferenced temporary store S99 and courier D90 must succeed.
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/stores/S99", nil, nil); code != 200 {
		t.Fatalf("delete unreferenced store S99 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/couriers/D90", nil, nil); code != 200 {
		t.Fatalf("delete unreferenced courier D90 expected 200, got %d", code)
	}
	if code := doJSON(t, admin, http.MethodDelete, srv.URL+"/api/stores/S99", nil, nil); code != 404 {
		t.Fatalf("delete missing store S99 expected 404, got %d", code)
	}
}
