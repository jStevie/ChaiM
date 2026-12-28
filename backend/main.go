package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

//go:embed schema.sql
var schema string

type server struct {
	db    *pgxpool.Pool
	cache *redis.Client
}

type request struct {
	*server
	context.Context
	w    http.ResponseWriter
	r    *http.Request
	user int
}

type problem struct {
	status  int
	message string
}

func (p problem) Error() string    { return p.message }
func invalid(message string) error { return problem{400, message} }

var forbidden = problem{403, "You don't have permission to do that."}
var signedOut = problem{401, "Please sign in again."}

func main() {
	ctx := context.Background()
	pass, err := os.ReadFile("/keys/postgres")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig("host=database dbname=chaim user=postgres sslmode=disable")
	if err != nil {
		log.Fatal(err)
	}
	cfg.ConnConfig.Password = strings.TrimSpace(string(pass))
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(ctx, schema); err != nil {
		log.Fatal(err)
	}
	s := &server{db: db, cache: redis.NewClient(&redis.Options{Addr: "redis:6379"})}
	defer s.cache.Close()
	httpServer := http.Server{Addr: ":3210", Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	log.Print("ChaiM ready on :3210")
	log.Fatal(httpServer.ListenAndServe())
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handle(false, (*request).health))
	mux.HandleFunc("POST /api/register", s.handle(false, (*request).register))
	mux.HandleFunc("POST /api/login", s.handle(false, (*request).login))
	mux.HandleFunc("POST /api/logout", s.handle(true, (*request).logout))
	mux.HandleFunc("POST /api/profile", s.handle(true, (*request).profile))
	mux.HandleFunc("POST /api/friends", s.handle(true, (*request).friend))
	mux.HandleFunc("POST /api/conversations", s.handle(true, (*request).conversation))
	mux.HandleFunc("GET /api/state", s.handle(true, (*request).state))
	mux.HandleFunc("GET /api/live", s.handle(true, (*request).live))
	mux.HandleFunc("POST /api/spaces", s.handle(true, (*request).createSpace))
	mux.HandleFunc("POST /api/join", s.handle(true, (*request).join))
	mux.HandleFunc("POST /api/spaces/{id}/channels", s.handle(true, (*request).createChannel))
	mux.HandleFunc("POST /api/spaces/{id}/role", s.handle(true, (*request).role))
	mux.HandleFunc("POST /api/spaces/{id}/invite", s.handle(true, (*request).rotateInvite))
	mux.HandleFunc("POST /api/channels/{id}/messages", s.handle(true, (*request).send))
	mux.HandleFunc("POST /api/channels/{id}/read", s.handle(true, (*request).read))
	mux.HandleFunc("POST /api/channels/{id}/call", s.handle(true, (*request).call))
	mux.HandleFunc("PATCH /api/messages/{id}", s.handle(true, (*request).edit))
	mux.HandleFunc("DELETE /api/messages/{id}", s.handle(true, (*request).remove))
	mux.HandleFunc("POST /api/messages/{id}/react", s.handle(true, (*request).react))
	mux.HandleFunc("GET /api/files/{id}", s.handle(true, (*request).download))
	mux.Handle("GET /", http.FileServer(http.Dir("/web")))
	protected := http.NewCrossOriginProtection().Handler(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		protected.ServeHTTP(w, r)
	})
}

func (s *server) handle(auth bool, fn func(*request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := &request{server: s, Context: r.Context(), w: w, r: r}
		w.Header().Set("Cache-Control", "no-store")
		var result any
		var err error
		if auth {
			q.user, err = q.identity()
		}
		if err == nil {
			result, err = fn(q)
		}
		if err == nil && result == nil {
			return
		} // WebSocket or file response.
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			var p problem
			var pgErr *pgconn.PgError
			switch {
			case errors.As(err, &p):
			case errors.Is(err, pgx.ErrNoRows):
				p = problem{404, "That item is unavailable."}
			case errors.As(err, &pgErr) && pgErr.Code == "23505":
				p = problem{409, "That name or request already exists."}
			default:
				log.Printf("%s: %v", r.Pattern, err)
				p = problem{500, "Couldn't complete the request. Try again."}
			}
			w.WriteHeader(p.status)
			result = map[string]string{"error": p.message}
		}
		if err := json.NewEncoder(w).Encode(result); err != nil {
			log.Print(err)
		}
	}
}

func (q *request) health() (any, error) {
	if err := q.db.Ping(q); err != nil {
		return nil, err
	}
	return true, q.cache.Ping(q).Err()
}

func (q *request) decode(value any) error {
	if q.r.Header.Get("Content-Type") != "application/json" {
		return invalid("Expected JSON.")
	}
	d := json.NewDecoder(http.MaxBytesReader(q.w, q.r.Body, 16384))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil {
		return invalid("Invalid request.")
	}
	return nil
}

func (q *request) id() int {
	id, err := strconv.ParseInt(q.r.PathValue("id"), 10, 32)
	if err != nil || id < 1 {
		return 0
	} // Database IDs start at 1; no row will match.
	return int(id)
}

func (q *request) list(query string, args ...any) ([]map[string]any, error) {
	rows, err := q.db.Query(q, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToMap)
}
