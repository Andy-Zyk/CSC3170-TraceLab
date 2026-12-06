package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"sync"

	_ "github.com/lib/pq"
)

type user struct {
	Name string `json:"name"`
	ID   string `json:"id"`
	Role string `json:"role"`
}
type app struct {
	db       *sql.DB
	sessions sync.Map
}
type problem struct {
	status  int
	message string
}

func (p problem) Error() string { return p.message }

type route func(http.ResponseWriter, *http.Request, user) (any, error)

func (a *app) handle(role string, f route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var u user
		if c, e := r.Cookie("tracelab"); e == nil {
			if v, ok := a.sessions.Load(c.Value); ok {
				u = v.(user)
			}
		}
		var value any
		var err error
		switch {
		case role != "" && u.ID == "":
			err = problem{401, "请先登录"}
		case role != "" && role != "any" && role != u.Role:
			err = problem{403, "当前角色无权操作"}
		default:
			value, err = f(w, r, u)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err != nil {
			var p problem
			if !errors.As(err, &p) {
				log.Printf("%s: %v", r.URL.Path, err)
				p = problem{500, "数据库操作失败"}
			}
			w.WriteHeader(p.status)
			value = map[string]string{"error": p.message}
		}
		json.NewEncoder(w).Encode(value)
	}
}
func input(r *http.Request, v any) error {
	if json.NewDecoder(r.Body).Decode(v) != nil {
		return problem{400, "请求格式无效"}
	}
	return nil
}
func (a *app) login(w http.ResponseWriter, r *http.Request, _ user) (any, error) {
	var in struct{ Username, Password string }
	if e := input(r, &in); e != nil {
		return nil, e
	}
	var u user
	e := a.db.QueryRowContext(r.Context(), `SELECT username,display_name,role FROM account WHERE username=$1 AND password_hash=crypt($2,password_hash)`, in.Username, in.Password).Scan(&u.ID, &u.Name, &u.Role)
	if e == sql.ErrNoRows {
		return nil, problem{401, "账号或密码错误"}
	}
	if e != nil {
		return nil, e
	}
	b := make([]byte, 32)
	if _, e = rand.Read(b); e != nil {
		return nil, e
	}
	if old, e := r.Cookie("tracelab"); e == nil {
		a.sessions.Delete(old.Value)
	}
	token := hex.EncodeToString(b)
	a.sessions.Store(token, u)
	http.SetCookie(w, &http.Cookie{Name: "tracelab", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return u, nil
}
func (a *app) list(r *http.Request, q string, args ...any) (any, error) {
	var result json.RawMessage
	e := a.db.QueryRowContext(r.Context(), "SELECT COALESCE(json_agg(rows),'[]') FROM ("+q+") rows", args...).Scan(&result)
	return result, e
}
func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://tracelab:local_tracelab@127.0.0.1:55432/tracelab?sslmode=disable"
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	if e = db.Ping(); e != nil {
		log.Fatal(e)
	}
	a := &app{db: db}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", a.handle("", a.login))
	mux.HandleFunc("GET /api/me", a.handle("any", func(_ http.ResponseWriter, _ *http.Request, u user) (any, error) { return u, nil }))
	mux.HandleFunc("POST /api/logout", a.handle("any", func(w http.ResponseWriter, r *http.Request, u user) (any, error) {
		c, _ := r.Cookie("tracelab")
		a.sessions.Delete(c.Value)
		http.SetCookie(w, &http.Cookie{Name: "tracelab", Path: "/", MaxAge: -1})
		return true, nil
	}))
	mux.HandleFunc("GET /api/menu", a.handle("any", func(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
		return a.list(r, `SELECT i.id,i.name,i.price_cents,s.name AS store FROM menu_item i JOIN store s ON s.id=i.store_id ORDER BY i.id`)
	}))
	mux.HandleFunc("GET /api/orders", a.handle("any", a.orders))
	mux.HandleFunc("POST /api/orders", a.handle("student", a.create))
	mux.HandleFunc("POST /api/orders/{id}/edit", a.handle("student", a.change))
	mux.HandleFunc("POST /api/orders/{id}/receive", a.handle("student", a.change))
	mux.HandleFunc("POST /api/orders/{id}/assign", a.handle("admin", a.change))
	mux.HandleFunc("POST /api/orders/{id}/dispatch", a.handle("admin", a.dispatch))
	mux.HandleFunc("GET /api/batches", a.handle("admin", func(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
		return a.list(r, `SELECT * FROM available_batch WHERE remaining>0 ORDER BY id`)
	}))
	mux.HandleFunc("GET /api/trace/{lot}", a.handle("admin", a.trace))
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	log.Printf("TraceLab API %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}
