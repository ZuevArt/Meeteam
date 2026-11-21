package prototype

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"meeteam/internal/importer"
)

//go:embed migrations/*.sql
var migrations embed.FS

type App struct {
	DB       *pgxpool.Pool
	Origin   string
	mux      *http.ServeMux
	rateMu   sync.Mutex
	attempts map[string][]time.Time
}
type User struct {
	ID    string `json:"id"`
	Email string `json:"email"`
	Role  string `json:"role"`
	CSRF  string `json:"csrf,omitempty"`
}
type request struct {
	context.Context
	r       *http.Request
	w       http.ResponseWriter
	tx      pgx.Tx
	user    User
	cookies []*http.Cookie
}
type problem struct {
	Status        int
	Code, Message string
}

func (e *problem) Error() string    { return e.Message }
func bad(message string) error      { return &problem{422, "validation", message} }
func conflict(message string) error { return &problem{409, "conflict", message} }
func forbidden() error {
	return &problem{403, "forbidden", "Недостаточно прав для этого действия"}
}
func uid() string {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func hash(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func jsonBytes(v any) []byte { b, _ := json.Marshal(v); return b }
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (q *request) decode(v any) error {
	d := json.NewDecoder(http.MaxBytesReader(q.w, q.r.Body, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return bad("Проверьте формат полей запроса")
	}
	var extra any
	if err := d.Decode(&extra); err == io.EOF {
		return nil
	}
	return bad("Ожидается один JSON-объект")
}
func Open(ctx context.Context) (*App, error) {
	if err := LoadEnv(); err != nil {
		return nil, err
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("DATABASE_URL is required; see .env.example (LEGACY_POC=true enables the old parser demo)")
	}
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err = db.Ping(ctx); err != nil {
		db.Close()
		return nil, err
	}
	a := &App{DB: db, Origin: strings.TrimRight(env("APP_ORIGIN", "http://localhost:8080"), "/"), mux: http.NewServeMux(), attempts: map[string][]time.Time{}}
	if _, err = url.ParseRequestURI(a.Origin); err != nil {
		db.Close()
		return nil, err
	}
	return a, nil
}
func (a *App) Migrate(ctx context.Context) error {
	tx, err := a.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661121)"); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations(version text PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now())"); err != nil {
		return err
	}
	entries, _ := migrations.ReadDir("migrations")
	for _, e := range entries {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version=$1)", e.Name()).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		b, _ := migrations.ReadFile("migrations/" + e.Name())
		if _, err = tx.Exec(ctx, string(b)); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES($1)", e.Name()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
func (a *App) route(pattern, access string, fn func(*request) (any, error)) {
	a.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		rid := uid()
		w.Header().Set("X-Request-ID", rid)
		fail := func(err error) {
			status, code, message := 500, "internal", "Не удалось выполнить запрос"
			var p *problem
			var pe *pgconn.PgError
			if errors.As(err, &p) {
				status, code, message = p.Status, p.Code, p.Message
			} else if errors.Is(err, pgx.ErrNoRows) {
				status, code, message = 404, "not_found", "Запись не найдена"
			} else if errors.As(err, &pe) && pe.Code == "23505" {
				status, code, message = 409, "conflict", "Такая запись уже существует"
			} else {
				slog.Error("api failed", "request_id", rid, "error", err)
			}
			reply(w, status, map[string]any{"code": code, "message": message, "request_id": rid})
		}
		write := r.Method != "GET" && r.Method != "HEAD"
		if write {
			origin := r.Header.Get("Origin")
			if origin != "" && origin != a.Origin {
				fail(forbidden())
				return
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				fail(forbidden())
				return
			}
		}
		tx, err := a.DB.Begin(ctx)
		if err != nil {
			fail(err)
			return
		}
		defer tx.Rollback(ctx)
		q := &request{Context: ctx, r: r, w: w, tx: tx}
		if write {
			if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(661122)"); err != nil {
				fail(err)
				return
			}
		}
		if c, e := r.Cookie("meeteam_session"); e == nil {
			err = tx.QueryRow(ctx, `SELECT u.id,u.email,u.role,s.csrf FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`, hash(c.Value)).Scan(&q.user.ID, &q.user.Email, &q.user.Role, &q.user.CSRF)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				fail(err)
				return
			}
		}
		if access != "public" && q.user.ID == "" {
			fail(&problem{401, "unauthorized", "Войдите в аккаунт"})
			return
		}
		if access == "admin" && q.user.Role != "admin" {
			fail(forbidden())
			return
		}
		if write && q.user.ID != "" && r.Header.Get("X-CSRF-Token") != q.user.CSRF {
			fail(&problem{403, "csrf", "Обновите страницу и повторите действие"})
			return
		}
		payload, err := fn(q)
		if err != nil {
			fail(err)
			return
		}
		if err = tx.Commit(ctx); err != nil {
			fail(err)
			return
		}
		for _, cookie := range q.cookies {
			http.SetCookie(w, cookie)
		}
		reply(w, 200, payload)
	})
}
func list(q *request, query string, args ...any) ([]map[string]any, error) {
	rows, err := q.tx.Query(q, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var raw []byte
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		var v map[string]any
		if err = json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func one(q *request, query string, args ...any) (map[string]any, error) {
	rows, err := list(q, query, args...)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, pgx.ErrNoRows
	}
	return rows[0], nil
}
func (a *App) Handler() http.Handler {
	a.authRoutes()
	a.eventRoutes()
	a.teamRoutes()
	a.importRoutes()
	a.route("GET /api/health", "public", func(q *request) (any, error) {
		var n int
		err := q.tx.QueryRow(q, "SELECT 1").Scan(&n)
		return map[string]any{"status": "ok", "database": n == 1}, err
	})
	a.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			reply(w, 404, map[string]string{"message": "Маршрут не найден"})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/parser-lab") {
			http.NotFound(w, r)
			return
		}
		root := env("WEB_DIST", "web/dist")
		path := filepath.Join(root, filepath.Clean(r.URL.Path))
		if info, e := os.Stat(path); e == nil && !info.IsDir() {
			http.ServeFile(w, r, path)
			return
		}
		http.ServeFile(w, r, filepath.Join(root, "index.html"))
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		a.mux.ServeHTTP(w, r)
	})
}
func Serve(_ []importer.Adapter) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	a, err := Open(ctx)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	if err = a.Migrate(ctx); err != nil {
		return err
	}
	srv := &http.Server{Addr: env("HTTP_ADDR", "127.0.0.1:8080"), Handler: a.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	slog.Info("Meeteam prototype listening", "address", srv.Addr)
	err = srv.ListenAndServe()
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return fmt.Errorf("serve: %w", err)
}

func (q *request) setCookie(c *http.Cookie) { q.cookies = append(q.cookies, c) }
