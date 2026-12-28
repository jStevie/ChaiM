package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestPostgreSQLPrimaryAndCaches(t *testing.T) {
	if os.Getenv("CHAIM_CHECK_DATABASE") == "" {
		t.Skip("requires isolated PostgreSQL primary")
	}
	cfg, err := exportConfig(os.Getenv("CHAIM_LOCAL_URL"))
	if err != nil || cfg.ConnConfig.Host != "primary" || cfg.ConnConfig.Database != "chaim" {
		t.Fatal("requires chaim-check primary")
	}
	s := seedAdmin(t)
	ctx := t.Context()
	execLocal(t, s.db.DB, `INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'first','initial');
		INSERT INTO attachments VALUES(1,'img','application/octet-stream',x'00ff01')`)
	_, err = s.transferStore(ctx, storageRequest{Action: "switch", Target: "Local PostgreSQL"}, "a")
	if err != nil {
		t.Fatal(err)
	}
	q := &request{server: s, user: 1, key: "a", Context: ctx}
	if !s.db.pg || s.reads != nil {
		t.Fatal("not a PostgreSQL-only chat store")
	}
	if err = s.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = s.initialize(ctx, s.root); err != nil || !s.db.pg {
		t.Fatal("primary choice lost on restart", err)
	}
	if w := postJSON(s.routes(), "settings", "first", map[string]any{"changes": preset("Mixed"), "version": s.version, "reviewed": true}); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	execLocal(t, s.db.DB, "INSERT INTO channels(name,registered,listed) VALUES('listed',true,true)")
	for _, caches := range [][2]bool{{false, false}, {true, false}, {false, true}, {true, true}} {
		next := s.control
		next.DirectoryCache, next.MessageCache = caches[0], caches[1]
		if err = s.configureCache(next); err != nil {
			t.Fatal(err)
		}
		s.control = next
		for range 2 {
			list, err := q.publicDirectory()
			if err != nil || len(list) != 1 {
				t.Fatal("listing", err)
			}
			messages, err := q.recentMessages(1, 60)
			if err != nil || len(messages) != 1 || messages[0]["body"] != "initial" {
				t.Fatal("messages", err)
			}
		}
		if s.reads != nil {
			var entries int
			if err = s.reads.db.QueryRow("SELECT count(*) FROM entries").Scan(&entries); err != nil || entries != map[[2]bool]int{{true, false}: 1, {false, true}: 1, {true, true}: 2}[caches] {
				t.Fatal("cache count", entries, err)
			}
		}
	}
	execLocal(t, s.db.DB, `UPDATE channels SET listed=false; UPDATE messages SET body='edited',edited=true;
		INSERT INTO reactions VALUES(1,1,'love')`)
	list, err := q.publicDirectory()
	if err != nil || len(list) != 0 {
		t.Fatal("stale listing", err)
	}
	messages, err := q.recentMessages(1, 60)
	if err != nil || messages[0]["body"] != "edited" || messages[0]["edited"] != true {
		t.Fatal("stale edit", err)
	}
	execLocal(t, s.db.DB, `UPDATE community_members SET role='banned' WHERE user_id=1`)
	if _, err = q.recentMessages(1, 60); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("cache bypassed membership", err)
	}
	execLocal(t, s.db.DB, `UPDATE community_members SET role='owner' WHERE user_id=1; UPDATE messages SET queued_until=now()-interval '1 minute'`)
	messages, err = q.recentMessages(1, 60)
	if err != nil || len(messages) != 0 {
		t.Fatal("expired cache", err)
	}
	execLocal(t, s.db.DB, `UPDATE messages SET queued_until=NULL; INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'first','delete')`)
	if messages, err = q.recentMessages(1, 60); err != nil || len(messages) != 2 {
		t.Fatal("missing message", err)
	}
	execLocal(t, s.db.DB, "DELETE FROM messages WHERE body='delete'")
	if messages, err = q.recentMessages(1, 60); err != nil || len(messages) != 1 {
		t.Fatal("stale deletion", err)
	}
	if err = s.reads.db.Close(); err != nil {
		t.Fatal(err)
	}
	s.reads = nil
	execLocal(t, s.db.DB, `UPDATE channels SET listed=true WHERE name='listed'; UPDATE messages SET body='fresh'`)
	if list, err = q.publicDirectory(); err != nil || len(list) != 1 {
		t.Fatal("directory unavailable when the optional cache is missing", err)
	}
	if messages, err = q.recentMessages(1, 60); err != nil || len(messages) != 1 || messages[0]["body"] != "fresh" {
		t.Fatal("did not read fresh messages from the primary", err)
	}
	if err = s.configureCache(s.control); err != nil {
		t.Fatal(err)
	}
	if os.Getenv("CHAIM_CHECK_REDIS") == "redis:6379" {
		s.cache = redis.NewClient(&redis.Options{Addr: "redis:6379"})
		defer s.cache.Close()
		h := s.routes()
		w := postJSON(h, "guest", "", map[string]string{"nickname": "pg_local"})
		if w.Code != 200 {
			t.Fatal("PostgreSQL guest", w.Code, w.Body)
		}
		token := w.Result().Cookies()[0].Value
		for _, req := range []struct {
			path string
			data map[string]string
		}{
			{"nick", map[string]string{"nickname": "pg_new"}},
			{"register-nick", map[string]string{"password": "isolated-check"}},
			{"join", map[string]string{"name": "new_pg"}},
			{"msg", map[string]string{"nickname": "first", "body": "queued"}},
			{"communities", map[string]string{"name": "New Community"}},
		} {
			w = postJSON(h, req.path, token, req.data)
			if w.Code != 200 {
				t.Fatal(req.path, w.Code, w.Body)
			}
		}
		if w = postJSON(h, "groups", token, map[string]any{"name": "Group", "members": []string{"first", "second"}}); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		if w = postJSON(h, "channels/1/messages", "first", map[string]any{"body": "for @second"}); w.Code != 200 {
			t.Fatal("PostgreSQL mention", w.Code, w.Body)
		}
		var id int64
		var mentions string
		if err = s.db.QueryRow("SELECT id,mentions FROM messages WHERE body='for @second'").Scan(&id, &mentions); err != nil || mentions != ",2," {
			t.Fatal("PostgreSQL mentions", mentions, err)
		}
		if w = postJSON(h, "channels/1/messages", "second", map[string]any{"body": "answer", "replyTo": id}); w.Code != 200 {
			t.Fatal("PostgreSQL reply", w.Code, w.Body)
		}
		if w = postJSON(h, fmt.Sprintf("messages/%d/pin", id), "first", map[string]any{"pinned": true}); w.Code != 200 {
			t.Fatal("PostgreSQL pin", w.Code, w.Body)
		}
		r := httptest.NewRequest("GET", "/api/state?channel=1", nil)
		r.AddCookie(&http.Cookie{Name: sessionName, Value: "second"})
		w = httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var state struct {
			Channels []struct {
				ID       int64 `json:"id"`
				Mentions int   `json:"mentions"`
			} `json:"channels"`
			Messages []struct {
				ID        int64  `json:"id"`
				Mentioned bool   `json:"mentioned"`
				Pinned    bool   `json:"pinned"`
				ReplyTo   *int64 `json:"reply_to"`
			} `json:"messages"`
			Pins []struct {
				ID int64 `json:"id"`
			} `json:"pins"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &state); err != nil || w.Code != 200 {
			t.Fatal("PostgreSQL state", w.Code, err)
		}
		found := map[string]bool{}
		for _, c := range state.Channels {
			found["mentions"] = found["mentions"] || c.ID == 1 && c.Mentions == 1
		}
		for _, m := range state.Messages {
			found["mentioned"] = found["mentioned"] || m.ID == id && m.Mentioned && m.Pinned
			found["reply"] = found["reply"] || m.ReplyTo != nil && *m.ReplyTo == id
		}
		if !found["mentions"] || !found["mentioned"] || !found["reply"] || len(state.Pins) != 1 || state.Pins[0].ID != id {
			t.Fatalf("PostgreSQL replies, mentions or pins: %s", w.Body)
		}
	}
	_, err = s.transferStore(ctx, storageRequest{Action: "switch", Target: localPrimary}, "a")
	if err != nil || s.db.pg || s.reads != nil {
		t.Fatal("move back to SQLite", err)
	}
	if _, err = s.transferStore(ctx, storageRequest{Action: "switch", Target: "Local PostgreSQL"}, "a"); err == nil || s.db.pg {
		t.Fatal("overwrote old primary")
	}
}
