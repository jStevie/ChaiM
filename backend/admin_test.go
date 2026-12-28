package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
)

func newTestServer(t *testing.T) *server {
	t.Helper()
	t.Setenv("DATABASE_URL", "")
	s := &server{}
	if err := s.initialize(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		s.db.Close()
		if s.reads != nil {
			s.reads.db.Close()
		}
	})
	return s
}

func seedAdmin(t *testing.T) *server {
	t.Helper()
	s := newTestServer(t)
	hash, err := bcrypt.GenerateFromPassword([]byte("isolated-check"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	execLocal(t, s.db.DB, `INSERT INTO users(username,display,password,primary_nickname,account_key)
		VALUES('first','First',?1,'first','a'),('second','Second',?1,'second','b'),('other','Other',?1,'other','c')`, hash)
	execLocal(t, s.db.DB, `INSERT INTO registered_nicknames SELECT username,id FROM users;
		INSERT INTO communities(name,invite,commons) VALUES('ChaiM Commons','local',true);
		INSERT INTO community_members VALUES(1,1,'owner'),(1,2,'member'),(1,3,'member');
		INSERT INTO channels(name,community_id,registered,keep_history) VALUES('general',1,true,true)`)
	execLocal(t, s.db.DB, `INSERT INTO sessions(digest,user_id,guest,expires)
		VALUES(?1,1,false,datetime('now','+7 days','subsec')),(?2,2,false,datetime('now','+7 days','subsec'))`, digest("first"), digest("second"))
	raw, err := json.Marshal(s.flags)
	if err != nil {
		t.Fatal(err)
	}
	execLocal(t, s.db.DB, "UPDATE app_meta SET installation=?1,options=?2", s.control.ID, string(raw))
	c := s.control.clone()
	c.Ready = true
	c.Admins["a"] = true
	if err = s.saveControl(c); err != nil {
		t.Fatal(err)
	}
	return s
}

func postJSON(handler http.Handler, path, user string, data any) *httptest.ResponseRecorder {
	body, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	req := httptest.NewRequest("POST", "/api/"+path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if user != "" {
		req.AddCookie(&http.Cookie{Name: sessionName, Value: user})
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestIsolatedStartupGuards(t *testing.T) {
	for _, env := range profiles {
		t.Setenv(env, "")
	}
	root := t.TempDir()
	t.Setenv("CHAIM_CHECK_PROJECT", "")
	if checkTestMode(root) == nil {
		t.Fatal("accepted test mode outside chaim-check")
	}
	t.Setenv("CHAIM_CHECK_PROJECT", "chaim-check")
	t.Setenv("DATABASE_URL", "postgresql://chaim_app@database:5432/chaim?sslmode=disable")
	if err := checkTestMode(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DATABASE_URL", "postgresql://chaim_app@outside.invalid:5432/chaim?sslmode=disable")
	if checkTestMode(root) == nil {
		t.Fatal("accepted an external export destination")
	}
	t.Setenv("DATABASE_URL", "")
	if err := os.WriteFile(filepath.Join(root, "chaim.sqlite"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if checkTestMode(root) == nil {
		t.Fatal("accepted an existing data directory")
	}
}

func TestIsolatedStartupAccounts(t *testing.T) {
	s := newTestServer(t)
	admin := credentials{Username: "test_admin", Password: "isolated-admin"}
	member := credentials{Username: "test_user", Password: "isolated-member"}
	t.Setenv("CHAIM_CHECK_ADMIN_PASSWORD", admin.Password)
	t.Setenv("CHAIM_CHECK_USER_PASSWORD", "")
	if err := s.setupTestAccounts(t.Context()); err == nil || s.control.Ready {
		t.Fatal("opened an incomplete test installation")
	}
	t.Setenv("CHAIM_CHECK_USER_PASSWORD", member.Password)
	if err := s.setupTestAccounts(t.Context()); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM users)=2 AND NOT EXISTS(SELECT 1 FROM sessions)`).
		Scan(&ok); err != nil || !ok || !s.control.Ready || len(s.control.Admins) != 1 {
		t.Fatal("expected two signed-out accounts and one Admin", err)
	}
	if err := s.setupTestAccounts(t.Context()); err == nil {
		t.Fatal("setup ran twice")
	}
	if os.Getenv("CHAIM_CHECK_REDIS") == "redis:6379" {
		s.cache = redis.NewClient(&redis.Options{Addr: "redis:6379"})
		defer s.cache.Close()
		h := s.routes()
		for _, test := range []struct {
			account credentials
			role    string
			admin   bool
		}{{admin, "owner", true}, {member, "member", false}} {
			login := postJSON(h, "login", "", test.account)
			if login.Code != 200 || len(login.Result().Cookies()) != 1 {
				t.Fatal(test.account.Username, "login failed", login.Code)
			}
			r := httptest.NewRequest("GET", "/api/state", nil)
			r.AddCookie(login.Result().Cookies()[0])
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var state snapshot
			if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || w.Code != 200 ||
				state.Admin != test.admin || (len(state.Sections) > 0) != test.admin ||
				len(state.Communities) != 1 || state.Communities[0]["role"] != test.role {
				t.Fatal(test.account.Username, "unexpected access or Commons role", w.Code, err)
			}
		}
	}
}

func TestSetupOnce(t *testing.T) {
	if os.Getenv("CHAIM_CHECK_REDIS") != "redis:6379" {
		t.Skip("needs isolated Redis")
	}
	s := newTestServer(t)
	s.cache = redis.NewClient(&redis.Options{Addr: "redis:6379"})
	defer s.cache.Close()
	h := s.routes()
	if w := postJSON(h, "register", "", map[string]string{}); w.Code != 401 {
		t.Fatal(w.Code)
	}
	code, err := s.operator(t.Context(), []string{"authorize"})
	if err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"reviewed": true, "code": "invalid", "nickname": "first", "password": "isolated-check"}
	if w := postJSON(h, "setup", "", input); w.Code != 400 {
		t.Fatal(w.Code)
	}
	input["code"] = code
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- postJSON(h, "setup", "", input).Code }()
	}
	a, b := <-results, <-results
	if min(a, b) != 200 || max(a, b) != 403 {
		t.Fatalf("setup race: %d, %d", a, b)
	}
	if _, err = s.operator(t.Context(), []string{"authorize"}); err == nil {
		t.Fatal("setup reopened")
	}
	var ok bool
	if err = s.db.QueryRow(`SELECT (SELECT count(*) FROM users)=1 AND
		(SELECT count(*) FROM access WHERE user_id=1 AND role='owner')=3`).Scan(&ok); err != nil || !ok {
		t.Fatal(err, ok)
	}
	if len(s.control.Admins) != 1 || s.flags["guests"] {
		t.Fatal("expected Classic with one Admin")
	}
	if w := postJSON(h, "register", "", map[string]string{"nickname": "next", "password": "isolated-check"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if _, err = s.operator(t.Context(), []string{"appoint", "next"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.operator(t.Context(), []string{"disable", "first", "next"}); err == nil {
		t.Fatal("unverified replacement")
	}
	if w := postJSON(h, "login", "", map[string]string{"nickname": "next", "password": "isolated-check"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if _, err = s.operator(t.Context(), []string{"disable", "first", "next"}); err != nil {
		t.Fatal(err)
	}
	if w := postJSON(h, "login", "", map[string]string{"nickname": "first", "password": "isolated-check"}); w.Code != 401 {
		t.Fatal("disabled Admin entered")
	}
	if err = s.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(s.root, "control", "installation.json")); err != nil {
		t.Fatal(err)
	}
	if err = (&server{}).initialize(t.Context(), s.root); err == nil {
		t.Fatal("missing controls reopened setup")
	}
}

func TestOperatorHandoffAndLastAdmin(t *testing.T) {
	s := seedAdmin(t)
	run := func(args ...string) error { _, err := s.operator(t.Context(), args); return err }
	if run("disable", "first") == nil || run("retire", "first") == nil {
		t.Fatal("lost sole Admin")
	}
	if err := run("appoint", "second"); err != nil {
		t.Fatal(err)
	}
	if run("retire", "first", "second") == nil {
		t.Fatal("unverified replacement")
	}
	s.control.Admins["b"] = true
	if run("retire", "first") == nil {
		t.Fatal("missing Commons handoff")
	}
	var group sync.WaitGroup
	var failures int
	for _, names := range [][]string{{"first", "second"}, {"second", "first"}} {
		group.Go(func() {
			if run("retire", names[0], names[1]) != nil {
				s.gate.Lock()
				failures++
				s.gate.Unlock()
			}
		})
	}
	group.Wait()
	if len(s.control.Admins) != 1 || failures != 1 {
		t.Fatalf("concurrent retirements: %d denied", failures)
	}
	var nick, key string
	if err := s.db.QueryRow(`SELECT username,account_key FROM users JOIN community_members ON user_id=id WHERE role='owner'`).Scan(&nick, &key); err != nil || !s.control.admin(key) {
		t.Fatal(err, "wrong Commons owner")
	}
	pass, err := s.operator(t.Context(), []string{"recover", nick})
	if err != nil {
		t.Fatal(err)
	}
	_, hash, err := adminLogin(t.Context(), s.db, key)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(pass)) != nil {
		t.Fatal("private recovery failed")
	}
	if err = s.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = s.initialize(t.Context(), s.root); err != nil || !s.control.admin(key) || !s.control.Ready {
		t.Fatal("authority changed on restart", err)
	}
}
