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
	"regexp"
	"strings"
	"sync"

	_ "github.com/lib/pq"
)

type user struct {
	Name  string `json:"name"`
	ID    string `json:"id"`
	Phone string `json:"phone"`
	Role  string `json:"role"`
}
type app struct {
	db       *sql.DB
	sessions sync.Map
	logSQL   bool
}

var sqlTokenRe = regexp.MustCompile(
	`('(?:''|[^'])*')` + // 1: SQL string literal
		`|(\$\d+)` + // 2: bind parameter ($1, $2, ...)
		`|\b(SELECT|FROM|WHERE|JOIN|LEFT|RIGHT|INNER|OUTER|ON|AND|OR|NOT|IN|IS|NULL|AS|ORDER|GROUP|BY|ASC|DESC|INSERT|INTO|VALUES|UPDATE|SET|DELETE|RETURNING|FOR|EXISTS|DISTINCT|WITH|COALESCE|SUM|COUNT|CASE|WHEN|THEN|ELSE|END)\b` + // 3: SQL keywords
		`|\b(row_to_json|json_agg|json_build_object|array_agg|string_agg|crypt|gen_salt)\b`, // 4: functions
)

func highlightSQL(query string) string {
	if os.Getenv("NO_COLOR") != "" {
		return query
	}
	const (
		reset   = "\x1b[0m"
		green   = "\x1b[32m"
		yellow  = "\x1b[1;33m"
		magenta = "\x1b[1;35m"
		cyan    = "\x1b[36m"
	)
	return sqlTokenRe.ReplaceAllStringFunc(query, func(tok string) string {
		switch {
		case strings.HasPrefix(tok, "'"):
			return green + tok + reset
		case strings.HasPrefix(tok, "$"):
			return yellow + tok + reset
		case tok == strings.ToUpper(tok):
			return magenta + tok + reset
		default:
			return cyan + tok + reset
		}
	})
}

func (a *app) traceSQL(label, query string, args ...any) {
	if !a.logSQL {
		return
	}
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(query), "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		if trimmed == "" {
			continue
		}
		lines = append(lines, "  "+highlightSQL(strings.TrimLeft(trimmed, " \t")))
	}
	if os.Getenv("NO_COLOR") != "" {
		log.Printf("\n── [SQL %s] args=%v ──\n%s\n", label, args, strings.Join(lines, "\n"))
		return
	}
	log.Printf("\n\x1b[90m──\x1b[0m \x1b[1;36m[SQL %s]\x1b[0m \x1b[1;33margs=%v\x1b[0m \x1b[90m──\x1b[0m\n%s\n", label, args, strings.Join(lines, "\n"))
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
			err = problem{401, "Please log in first"}
		case role != "" && role != "any" && role != u.Role:
			err = problem{403, "Insufficient permissions for this action"}
		default:
			value, err = f(w, r, u)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err != nil {
			var p problem
			if !errors.As(err, &p) {
				log.Printf("%s: %v", r.URL.Path, err)
				p = problem{500, "Database operation failed"}
			}
			w.WriteHeader(p.status)
			value = map[string]string{"error": p.message}
		}
		json.NewEncoder(w).Encode(value)
	}
}
func input(r *http.Request, v any) error {
	if json.NewDecoder(r.Body).Decode(v) != nil {
		return problem{400, "Invalid request payload"}
	}
	return nil
}
func (a *app) login(w http.ResponseWriter, r *http.Request, _ user) (any, error) {
	var in struct{ Username, Password string }
	if e := input(r, &in); e != nil {
		return nil, e
	}
	var u user
	e := a.db.QueryRowContext(r.Context(), `SELECT username,display_name,phone,role FROM account WHERE username=$1 AND password_hash=crypt($2,password_hash)`, in.Username, in.Password).Scan(&u.ID, &u.Name, &u.Phone, &u.Role)
	if e == sql.ErrNoRows {
		return nil, problem{401, "Invalid username or password"}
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
	a.traceSQL(r.Method+" "+r.URL.Path, q, args...)
	var result json.RawMessage
	e := a.db.QueryRowContext(r.Context(), "SELECT COALESCE(json_agg(rows),'[]') FROM ("+q+") rows", args...).Scan(&result)
	return result, e
}
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", a.handle("", a.login))
	mux.HandleFunc("POST /api/register", a.handle("", a.register))
	mux.HandleFunc("GET /api/me", a.handle("any", func(_ http.ResponseWriter, _ *http.Request, u user) (any, error) { return u, nil }))
	mux.HandleFunc("PATCH /api/me", a.handle("any", a.updateProfile))
	mux.HandleFunc("POST /api/logout", a.handle("any", func(w http.ResponseWriter, r *http.Request, u user) (any, error) {
		if c, err := r.Cookie("tracelab"); err == nil {
			a.sessions.Delete(c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: "tracelab", Path: "/", MaxAge: -1})
		return true, nil
	}))
	mux.HandleFunc("GET /api/stores", a.handle("any", func(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
		return a.list(r, `SELECT id, name FROM store ORDER BY id`)
	}))
	mux.HandleFunc("GET /api/stores/{id}", a.handle("any", a.getStore))
	mux.HandleFunc("POST /api/stores", a.handle("admin", a.createStore))
	mux.HandleFunc("PATCH /api/stores/{id}", a.handle("admin", a.updateStore))
	mux.HandleFunc("DELETE /api/stores/{id}", a.handle("admin", a.deleteStore))
	mux.HandleFunc("GET /api/couriers", a.handle("admin", func(_ http.ResponseWriter, r *http.Request, _ user) (any, error) {
		return a.list(r, `SELECT id, name FROM courier ORDER BY id`)
	}))
	mux.HandleFunc("POST /api/couriers", a.handle("admin", a.createCourier))
	mux.HandleFunc("DELETE /api/couriers/{id}", a.handle("admin", a.deleteCourier))
	mux.HandleFunc("GET /api/menu", a.handle("any", func(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
		return a.list(r, `SELECT i.id,i.store_id,i.name,i.price_cents,s.name AS store FROM menu_item i JOIN store s ON s.id=i.store_id ORDER BY i.id`)
	}))
	mux.HandleFunc("GET /api/orders", a.handle("any", a.orders))
	mux.HandleFunc("GET /api/orders/{id}", a.handle("any", a.orderDetail))
	mux.HandleFunc("POST /api/orders", a.handle("student", a.create))
	mux.HandleFunc("POST /api/orders/{id}/edit", a.handle("student", a.change))
	mux.HandleFunc("POST /api/orders/{id}/receive", a.handle("student", a.change))
	mux.HandleFunc("POST /api/orders/{id}/assign", a.handle("admin", a.change))
	mux.HandleFunc("POST /api/orders/{id}/dispatch", a.handle("admin", a.dispatch))
	mux.HandleFunc("GET /api/batches", a.handle("admin", func(_ http.ResponseWriter, r *http.Request, u user) (any, error) {
		return a.list(r, `SELECT id,item_id,remaining FROM available_batch WHERE remaining>0 ORDER BY cooked_at,id`)
	}))
	mux.HandleFunc("GET /api/trace/{lot}", a.handle("admin", a.trace))
	return mux
}
func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://tracelab:local_tracelab@127.0.0.1:15432/tracelab?sslmode=disable"
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	if e = db.Ping(); e != nil {
		log.Fatal(e)
	}
	a := &app{db: db, logSQL: os.Getenv("TRACELAB_LOG_SQL") == "1"}
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8081"
	}
	log.Printf("TraceLab API %s (sql_log=%v)", addr, a.logSQL)
	log.Fatal(http.ListenAndServe(addr, a.routes()))
}
