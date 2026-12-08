package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"github.com/lib/pq"
)

func pqCode(err error) string {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return string(pqErr.Code)
	}
	return ""
}

func (a *app) register(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	var in struct {
		Username    string `json:"username"`
		DisplayName string `json:"display_name"`
		Phone       string `json:"phone"`
		Password    string `json:"password"`
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	in.Username = strings.TrimSpace(in.Username)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Phone = strings.TrimSpace(in.Phone)
	if in.Username == "" || in.DisplayName == "" || len(in.Password) < 4 {
		return nil, problem{400, "Username, display name, and password (min 4 chars) are required"}
	}
	const q = `INSERT INTO account (username, display_name, phone, role, password_hash)
 VALUES ($1, $2, $3, 'student', crypt($4, gen_salt('bf')))
 RETURNING username, display_name, phone, role`
	a.traceSQL("POST /api/register", q, in.Username, in.DisplayName, in.Phone, "<redacted>")
	var u user
	e := a.db.QueryRowContext(r.Context(), q, in.Username, in.DisplayName, in.Phone, in.Password).
		Scan(&u.ID, &u.Name, &u.Phone, &u.Role)
	if e != nil {
		if pqCode(e) == "23505" {
			return nil, problem{409, "Username already exists"}
		}
		return nil, e
	}
	return u, nil
}

func (a *app) updateProfile(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
	var in struct {
		DisplayName string `json:"display_name"`
		Phone       string `json:"phone"`
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.Phone = strings.TrimSpace(in.Phone)
	if in.DisplayName == "" {
		return nil, problem{400, "Display name is required"}
	}
	const q = `UPDATE account SET display_name = $1, phone = $2 WHERE username = $3 RETURNING username, display_name, phone, role`
	a.traceSQL("PATCH /api/me", q, in.DisplayName, in.Phone, u.ID)
	var updated user
	e := a.db.QueryRowContext(r.Context(), q, in.DisplayName, in.Phone, u.ID).
		Scan(&updated.ID, &updated.Name, &updated.Phone, &updated.Role)
	if e != nil {
		return nil, e
	}
	if c, err := r.Cookie("tracelab"); err == nil {
		a.sessions.Store(c.Value, updated)
	}
	return updated, nil
}

func (a *app) getStore(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	id := strings.TrimSpace(r.PathValue("id"))
	const q = `SELECT id, name FROM store WHERE id = $1`
	a.traceSQL("GET /api/stores/"+id, q, id)
	var out struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	e := a.db.QueryRowContext(r.Context(), q, id).Scan(&out.ID, &out.Name)
	if e == sql.ErrNoRows {
		return nil, problem{404, "Store not found"}
	}
	return out, e
}

func (a *app) createStore(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	var in struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	in.ID = strings.TrimSpace(in.ID)
	in.Name = strings.TrimSpace(in.Name)
	if in.ID == "" || in.Name == "" {
		return nil, problem{400, "Store ID and name are required"}
	}
	const q = `INSERT INTO store (id, name) VALUES ($1, $2)`
	a.traceSQL("POST /api/stores", q, in.ID, in.Name)
	if _, e := a.db.ExecContext(r.Context(), q, in.ID, in.Name); e != nil {
		if pqCode(e) == "23505" {
			return nil, problem{409, "Store ID already exists"}
		}
		return nil, e
	}
	return in, nil
}

func (a *app) updateStore(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	id := strings.TrimSpace(r.PathValue("id"))
	var in struct {
		Name string `json:"name"`
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return nil, problem{400, "Store name is required"}
	}
	const q = `UPDATE store SET name = $1 WHERE id = $2 RETURNING id, name`
	a.traceSQL("PATCH /api/stores/"+id, q, in.Name, id)
	var out struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	e := a.db.QueryRowContext(r.Context(), q, in.Name, id).Scan(&out.ID, &out.Name)
	if e == sql.ErrNoRows {
		return nil, problem{404, "Store not found"}
	}
	return out, e
}

func (a *app) deleteStore(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	id := strings.TrimSpace(r.PathValue("id"))
	const q = `DELETE FROM store WHERE id = $1`
	a.traceSQL("DELETE /api/stores/"+id, q, id)
	res, e := a.db.ExecContext(r.Context(), q, id)
	if e != nil {
		if pqCode(e) == "23503" {
			return nil, problem{409, "Cannot delete store: referenced by existing menu items or orders"}
		}
		return nil, e
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, problem{404, "Store not found"}
	}
	return true, nil
}

func (a *app) createCourier(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	var in struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if e := input(r, &in); e != nil {
		return nil, e
	}
	in.ID = strings.TrimSpace(in.ID)
	in.Name = strings.TrimSpace(in.Name)
	if in.ID == "" || in.Name == "" {
		return nil, problem{400, "Courier ID and name are required"}
	}
	const q = `INSERT INTO courier (id, name) VALUES ($1, $2)`
	a.traceSQL("POST /api/couriers", q, in.ID, in.Name)
	if _, e := a.db.ExecContext(r.Context(), q, in.ID, in.Name); e != nil {
		if pqCode(e) == "23505" {
			return nil, problem{409, "Courier ID already exists"}
		}
		return nil, e
	}
	return in, nil
}

func (a *app) deleteCourier(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
	id := strings.TrimSpace(r.PathValue("id"))
	const q = `DELETE FROM courier WHERE id = $1`
	a.traceSQL("DELETE /api/couriers/"+id, q, id)
	res, e := a.db.ExecContext(r.Context(), q, id)
	if e != nil {
		if pqCode(e) == "23503" {
			return nil, problem{409, "Cannot delete courier: referenced by existing orders"}
		}
		return nil, e
	}
	n, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, problem{404, "Courier not found"}
	}
	return true, nil
}
