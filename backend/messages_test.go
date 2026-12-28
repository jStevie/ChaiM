package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/redis/go-redis/v9"
)

func TestRepliesMentionsAndPins(t *testing.T) {
	if os.Getenv("CHAIM_CHECK_REDIS") != "redis:6379" {
		t.Skip("needs isolated Redis")
	}
	s := seedAdmin(t)
	s.cache = redis.NewClient(&redis.Options{Addr: "redis:6379"})
	defer s.cache.Close()
	h := s.routes()
	execLocal(t, s.db.DB, `INSERT INTO channels(name,community_id,registered,keep_history) VALUES('other',1,true,true)`)
	expect := func(user, path string, data map[string]any, want int) {
		t.Helper()
		if w := postJSON(h, path, user, data); w.Code != want {
			t.Fatalf("%s %s: %d, %s", user, path, w.Code, w.Body)
		}
	}
	expect("first", "notes", map[string]any{}, 200)
	expect("first", "notes", map[string]any{}, 200)
	var notes int
	if err := s.db.QueryRow(`SELECT count(*) FROM channels WHERE private_group AND name='Saved Notes'
		AND created_by=1 AND (SELECT count(*) FROM channel_members WHERE channel_id=channels.id)=1`).Scan(&notes); err != nil || notes != 1 {
		t.Fatal("Saved Notes was not reused", notes, err)
	}
	expect("first", "channels/1/messages", map[string]any{"body": "hi @Second, @nobody and @second"}, 200)
	expect("first", "profile", map[string]any{
		"display": "First", "bio": "Owner", "presence": "invisible", "status": "Reviewing",
	}, 200)
	var mentions string
	if err := s.db.QueryRow("SELECT mentions FROM messages WHERE id=1").Scan(&mentions); err != nil || mentions != ",2," {
		t.Fatalf("mentions %q, %v", mentions, err)
	}
	expect("second", "channels/2/messages", map[string]any{"body": "elsewhere", "replyTo": 1}, 400)
	expect("second", "channels/1/messages", map[string]any{"body": "reply", "replyTo": 1}, 200)
	expect("second", "messages/1/pin", map[string]any{"pinned": true}, 404)
	expect("first", "messages/1/pin", map[string]any{"pinned": true}, 200)

	r := httptest.NewRequest("GET", "/api/state?channel=1", nil)
	r.AddCookie(&http.Cookie{Name: sessionName, Value: "second"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var state struct {
		Channels []struct {
			ID       int64 `json:"id"`
			Mentions int   `json:"mentions"`
		} `json:"channels"`
		Messages []struct {
			Mentioned    bool    `json:"mentioned"`
			Pinned       bool    `json:"pinned"`
			ReplyTo      *int64  `json:"reply_to"`
			ReplyDisplay *string `json:"reply_display"`
		} `json:"messages"`
		Pins    []map[string]any `json:"pins"`
		Members []struct {
			ID       int64  `json:"id"`
			Online   bool   `json:"online"`
			Presence string `json:"presence"`
			Status   string `json:"status"`
		} `json:"members"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil || w.Code != 200 {
		t.Fatal(w.Code, err)
	}
	if len(state.Channels) != 2 || state.Channels[0].Mentions != 1 || len(state.Messages) != 2 ||
		!state.Messages[0].Mentioned || !state.Messages[0].Pinned || state.Messages[1].Mentioned ||
		state.Messages[1].ReplyTo == nil || *state.Messages[1].ReplyTo != 1 || state.Messages[1].ReplyDisplay == nil ||
		len(state.Pins) != 1 {
		t.Fatalf("unexpected state: %s", w.Body)
	}
	found := false
	for _, member := range state.Members {
		if member.ID == 1 {
			found = !member.Online && member.Presence == "invisible" && member.Status == "Reviewing"
		}
	}
	if !found {
		t.Fatalf("profile status missing from state: %s", w.Body)
	}

	s.flags["pins"], s.flags["replies"] = false, false
	expect("first", "messages/1/pin", map[string]any{"pinned": false}, 403)
	expect("second", "channels/1/messages", map[string]any{"body": "reply", "replyTo": 1}, 400)

	execLocal(t, s.db.DB, `DELETE FROM community_members WHERE user_id=3;
		INSERT INTO sessions(digest,user_id,guest,expires) VALUES(?1,3,false,datetime('now','+7 days','subsec'))`,
		digest("other"))
	body, err := json.Marshal(map[string]any{
		"description": "Open for discovery", "listed": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("PATCH", "/api/communities/1", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(&http.Cookie{Name: sessionName, Value: "first"})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal("list Community", w.Code, w.Body)
	}
	expect("other", "communities/1/join", map[string]any{}, 200)
	var discovered bool
	if err := s.db.QueryRow(`SELECT listed AND description='Open for discovery'
		AND EXISTS(SELECT 1 FROM community_members WHERE community_id=1 AND user_id=3 AND role='member')
		FROM communities WHERE id=1`).Scan(&discovered); err != nil || !discovered {
		t.Fatal("Community discovery failed", discovered, err)
	}

	s.flags["inviteRegistration"] = true
	expect("first", "account-invites", map[string]any{}, 200)
	var invite string
	if err := s.db.QueryRow("SELECT code FROM account_invites WHERE used_by IS NULL").Scan(&invite); err != nil {
		t.Fatal("account invitation missing", err)
	}
	expect("", "register", map[string]any{"nickname": "blocked_account", "password": "test-password"}, 400)
	expect("", "register", map[string]any{"nickname": "invited_account", "password": "test-password", "invite": invite}, 200)
	expect("", "register", map[string]any{"nickname": "reused_account", "password": "test-password", "invite": invite}, 400)
}
