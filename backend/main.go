package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/redis/go-redis/v9"
)

type server struct {
	db          *store
	cache       *redis.Client
	gate        sync.RWMutex
	root        string
	control     installation
	flags       features
	history     []change
	version     string
	changed     chan struct{}
	setupDigest []byte
	setupUntil  time.Time
	moving      bool
	export      exportWorker
	reads       *readCache
	job         operation
	media       *callService
}

type request struct {
	*server
	context.Context
	w                           http.ResponseWriter
	r                           *http.Request
	user                        int64
	session                     []byte
	key                         string
	guestSession, staff, socket bool
	unlock                      func()
}

type problem struct {
	status  int
	message string
}

func (p problem) Error() string    { return p.message }
func invalid(message string) error { return problem{400, message} }

var forbidden = problem{403, "You don't have permission to do that."}
var signedOut = problem{401, "Please sign in again."}
var busyStore = problem{409, "A database operation is in progress. Try again when it finishes."}
var reconnecting = problem{503, "Reconnecting to the main database. Your draft is still here. Try again shortly."}

func main() {
	testMode := flag.Bool("test-mode", false, "start a disposable chaim-check instance with public test accounts")
	flag.Parse()
	if *testMode {
		if flag.NArg() != 0 {
			log.Fatal("Run --test-mode separately from Operator commands")
		}
		if err := checkTestMode("."); err != nil {
			log.Fatal(err)
		}
	} else if flag.NArg() > 0 {
		if err := runOperator(flag.Args()); err != nil {
			log.Fatal(err)
		}
		return
	}
	if err := os.MkdirAll("control", 0700); err != nil {
		log.Fatal(err)
	}
	if conn, err := net.DialTimeout("unix", socketPath, time.Second); err == nil {
		conn.Close()
		log.Fatal("Another ChaiM instance is using this volume")
	} else if errors.Is(err, syscall.ECONNREFUSED) {
		if err = os.Remove(socketPath); err != nil {
			log.Fatal(err)
		}
	}
	listener, err := net.Listen("unix", socketPath)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	ctx := context.Background()
	s := &server{cache: redis.NewClient(&redis.Options{Addr: "redis:6379"})}
	defer s.cache.Close()
	s.media, err = loadCallService()
	if err != nil {
		log.Fatal(err)
	}
	go s.connect(ctx, *testMode)
	go serveOperator(s, listener)
	go s.cleanup(ctx)
	go s.serveSignal()
	httpServer := http.Server{Addr: ":3210", Handler: s.routes(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	log.Fatal(httpServer.ListenAndServe())
}

func checkTestMode(root string) error {
	if os.Getenv("CHAIM_CHECK_PROJECT") != "chaim-check" {
		return errors.New("--test-mode requires the chaim-check project with compose.test.yml")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("--test-mode requires an empty, disposable data directory")
	}
	// A fresh SQLite store can start exporting as soon as setup finishes.
	hosts := map[string]string{defaultExport: "database", "Local PostgreSQL": "primary"}
	for name, env := range profiles {
		if !configured(name) {
			continue
		}
		cfg, err := exportConfig(os.Getenv(env))
		if err != nil || hosts[name] == "" || cfg.ConnConfig.Host != hosts[name] ||
			cfg.ConnConfig.Port != 5432 || cfg.ConnConfig.Database != "chaim" || len(cfg.ConnConfig.Fallbacks) != 0 {
			return errors.New("--test-mode only accepts the disposable chaim-check databases")
		}
	}
	return nil
}

func (s *server) connect(ctx context.Context, testMode bool) {
	for {
		s.gate.Lock()
		attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
		err := s.initialize(attempt, ".")
		if err == nil && testMode {
			err = s.setupTestAccounts(attempt)
		}
		cancel()
		if err == nil {
			if err = s.configureCache(s.control); err != nil {
				log.Printf("Local cache unavailable; reading from the main database (%T)", err)
			}
			s.restartExport()
			s.gate.Unlock()
			if testMode {
				log.Printf("TEST MODE: ChaiM ready at http://127.0.0.1:%s (public test accounts, temporary data)", os.Getenv("CHAIM_HTTP_PORT"))
			} else {
				log.Print("ChaiM ready on :3210")
			}
			return
		}
		if s.db != nil {
			s.db.Close()
			s.db = nil
		}
		if s.control.Primary == "" || s.control.Primary == localPrimary {
			log.Fatal(err)
		}
		if errors.Is(err, errUpgrade) {
			log.Fatal(errUpgrade.message)
		}
		if !errors.Is(err, reconnecting) && !postgresUnavailable(err) {
			log.Fatalf("Check the selected PostgreSQL profile, role and installation identity (%T)", err)
		}
		s.gate.Unlock()
		log.Print("Waiting for the configured PostgreSQL primary; no local writes")
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handle(false, (*request).health))
	mux.HandleFunc("GET /api/options", s.handle(false, (*request).options))
	mux.HandleFunc("POST /api/setup", s.handle(false, (*request).setup))
	mux.HandleFunc("GET /api/settings", s.handle(true, (*request).settings))
	mux.HandleFunc("POST /api/settings", s.handle(true, (*request).saveSettings))
	mux.HandleFunc("POST /api/grants", s.handle(true, (*request).grants))
	mux.HandleFunc("POST /api/account-invites", s.handle(true, (*request).accountInvite))
	mux.HandleFunc("POST /api/storage", s.handle(true, (*request).storageAction))
	mux.HandleFunc("POST /api/guest", s.handle(false, (*request).guest))
	mux.HandleFunc("POST /api/register", s.handle(false, (*request).register))
	mux.HandleFunc("POST /api/login", s.handle(false, (*request).login))
	mux.HandleFunc("POST /api/identify", s.handle(true, (*request).identify))
	mux.HandleFunc("POST /api/recover", s.handle(false, (*request).recoverNick))
	mux.HandleFunc("POST /api/nick", s.handle(true, (*request).nick))
	mux.HandleFunc("POST /api/register-nick", s.handle(true, (*request).registerNick))
	mux.HandleFunc("POST /api/logout", s.handle(true, (*request).logout))
	mux.HandleFunc("POST /api/profile", s.handle(true, (*request).profile))
	mux.HandleFunc("GET /api/state", s.handle(true, (*request).state))
	mux.HandleFunc("GET /api/live", s.handle(true, (*request).live))
	mux.HandleFunc("GET /api/directory", s.handle(true, (*request).directory))
	mux.HandleFunc("POST /api/join", s.handle(true, (*request).joinChannel))
	mux.HandleFunc("POST /api/part", s.handle(true, (*request).partChannel))
	mux.HandleFunc("POST /api/channels/{id}/register", s.handle(true, (*request).registerChannel))
	mux.HandleFunc("POST /api/channels/{id}/settings", s.handle(true, (*request).channelSettings))
	mux.HandleFunc("POST /api/channels/{id}/role", s.handle(true, (*request).channelRole))
	mux.HandleFunc("POST /api/msg", s.handle(true, (*request).privateMessage))
	mux.HandleFunc("POST /api/private", s.handle(true, (*request).openPrivate))
	mux.HandleFunc("POST /api/communities", s.handle(true, (*request).newCommunity))
	mux.HandleFunc("POST /api/communities/join", s.handle(true, (*request).joinCommunity))
	mux.HandleFunc("POST /api/communities/{id}/join", s.handle(true, (*request).joinDiscoveredCommunity))
	mux.HandleFunc("PATCH /api/communities/{id}", s.handle(true, (*request).editCommunity))
	mux.HandleFunc("POST /api/communities/{id}/invite", s.handle(true, (*request).replaceInvite))
	mux.HandleFunc("POST /api/communities/{id}/channels", s.handle(true, (*request).communityChannel))
	mux.HandleFunc("POST /api/communities/{id}/role", s.handle(true, (*request).communityRole))
	mux.HandleFunc("POST /api/friends", s.handle(true, (*request).friend))
	mux.HandleFunc("POST /api/notes", s.handle(true, (*request).notes))
	mux.HandleFunc("POST /api/groups", s.handle(true, (*request).group))
	mux.HandleFunc("POST /api/channels/{id}/messages", s.handle(true, (*request).send))
	mux.HandleFunc("POST /api/channels/{id}/read", s.handle(true, (*request).read))
	mux.HandleFunc("POST /api/channels/{id}/call", s.handle(true, (*request).call))
	mux.HandleFunc("PATCH /api/messages/{id}", s.handle(true, (*request).edit))
	mux.HandleFunc("DELETE /api/messages/{id}", s.handle(true, (*request).remove))
	mux.HandleFunc("POST /api/messages/{id}/react", s.handle(true, (*request).react))
	mux.HandleFunc("POST /api/messages/{id}/pin", s.handle(true, (*request).pin))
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
		// Hold a consistent authority, policy and store through the request.
		// A WebSocket releases this after subscribing, then rechecks on each event.
		if r.Method == "GET" || r.Pattern == "POST /api/channels/{id}/messages" || r.Pattern == "POST /api/channels/{id}/read" ||
			r.Pattern == "POST /api/messages/{id}/react" || r.Pattern == "POST /api/messages/{id}/pin" || r.Method == "PATCH" || r.Method == "DELETE" {
			s.gate.RLock()
			q.unlock = sync.OnceFunc(s.gate.RUnlock)
		} else {
			s.gate.Lock()
			q.unlock = sync.OnceFunc(s.gate.Unlock)
		}
		defer q.unlock()
		if s.db != nil && s.db.pg && r.Pattern != "GET /api/live" {
			ctx, cancel := context.WithTimeout(q.Context, 10*time.Second)
			defer cancel()
			q.Context = ctx
		}
		w.Header().Set("Cache-Control", "no-store")
		var result any
		var err error
		if s.db == nil {
			err = reconnecting
		} else if !s.control.Ready && r.Pattern != "GET /api/health" && r.Pattern != "GET /api/options" && r.Pattern != "POST /api/setup" {
			err = problem{401, "Finish Operator-authorized setup before entering ChaiM."}
		} else if auth {
			q.user, err = q.identity()
		}
		if err == nil {
			err = q.authorizeRoute()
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
			switch {
			case errors.As(err, &p):
			case errors.Is(err, sql.ErrNoRows):
				p = problem{404, "That item is unavailable."}
			case uniqueConflict(err):
				p = problem{409, "That name or request already exists."}
			default:
				var pg *pgconn.PgError
				switch {
				case s.db.pg && postgresUnavailable(err):
					log.Printf("%s: PostgreSQL connection interrupted (%T)", r.Pattern, err)
					p = reconnecting
				case errors.As(err, &pg):
					log.Printf("%s: PostgreSQL error %s", r.Pattern, pg.Code)
					p = problem{500, "PostgreSQL could not complete this request. Check the prepared schema and role."}
				default:
					log.Printf("%s: request failed (%T)", r.Pattern, err)
					p = problem{500, "Couldn't complete the request. Try again."}
				}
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
	if err := q.db.PingContext(q); err != nil {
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

func (q *request) id() int64 {
	id, err := strconv.ParseInt(q.r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0
	}
	return id
}
