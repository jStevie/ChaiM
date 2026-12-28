package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestSettingsAuthorityAndRevision(t *testing.T) {
	s := seedAdmin(t)
	h := s.routes()
	if _, err := s.operator(t.Context(), []string{"staff", "second"}); err != nil {
		t.Fatal(err)
	}
	if w := postJSON(h, "settings", "second", map[string]any{"version": s.version, "reviewed": true, "changes": features{"emoji": false}}); w.Code != 403 {
		t.Fatal("staff implicitly received Global Settings")
	}
	do := func(user, path string, data map[string]any, want int) {
		t.Helper()
		if path != "storage" {
			data["reviewed"] = true
		}
		if data["version"] == nil {
			data["version"] = s.version
		}
		if w := postJSON(h, path, user, data); w.Code != want {
			t.Fatalf("%s: %d, %s", path, w.Code, w.Body)
		}
	}
	before := s.version
	do("first", "grants", map[string]any{"nickname": "second", "sections": []string{appearance}}, 200)
	do("second", "grants", map[string]any{"nickname": "second", "sections": sections}, 403)
	do("second", "settings", map[string]any{"changes": preset("IRC")}, 403)
	do("second", "settings", map[string]any{"version": before, "changes": features{"emoji": false}}, 409)
	do("second", "settings", map[string]any{"changes": features{"emoji": false}}, 200)
	if s.flags["emoji"] || s.flags["guests"] || !s.flags["commons"] {
		t.Fatal("grant crossed sections")
	}
	do("first", "settings", map[string]any{"changes": features{"communities": false}}, 400)
	do("first", "settings", map[string]any{"changes": preset("Mixed")}, 200)
	execLocal(t, s.db.DB, `INSERT INTO users(username,display) VALUES('temp','Temp');
		INSERT INTO sessions(digest,user_id,guest,expires) VALUES(x'01',4,true,datetime('now','+2 minutes','subsec'))`)
	do("first", "settings", map[string]any{"changes": preset("Classic")}, 400)
	do("first", "settings", map[string]any{"changes": preset("Classic"), "endGuests": true}, 200)
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM sessions WHERE guest").Scan(&count); err != nil || count != 0 {
		t.Fatal("guest not revoked", err)
	}
	do("first", "grants", map[string]any{"nickname": "second", "sections": []string{}}, 200)
	do("second", "settings", map[string]any{"changes": features{"emoji": false}}, 403)
	do("second", "storage", map[string]any{"action": "backup"}, http.StatusForbidden)
	do("first", "settings", map[string]any{"changes": preset("IRC"), "endGuests": true}, 200)
	if err := s.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.initialize(t.Context(), s.root); err != nil || !s.flags["guests"] || s.flags["communities"] {
		t.Fatal("IRC not persisted", err)
	}
}

func TestSavedSettingsGainNewSwitches(t *testing.T) {
	s := seedAdmin(t)
	saved := preset("Classic")
	for _, key := range []string{"replies", "mentions", "formatting", "pins", "inviteRegistration"} {
		delete(saved, key)
	}
	saved["emoji"] = false
	reload := func(f features) error {
		t.Helper()
		raw, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		execLocal(t, s.db.DB, "UPDATE app_meta SET options=?1", string(raw))
		if err = s.db.Close(); err != nil {
			t.Fatal(err)
		}
		s.flags = nil
		return s.initialize(t.Context(), s.root)
	}
	if err := reload(saved); err != nil || !s.flags["replies"] || !s.flags["mentions"] || !s.flags["formatting"] ||
		!s.flags["pins"] || s.flags["inviteRegistration"] || s.flags["emoji"] {
		t.Fatal("earlier settings were not upgraded", err)
	}
	saved["unknown"] = true
	if reload(saved) == nil {
		t.Fatal("accepted an unknown switch")
	}
}

func TestPrivateHistoryRequiresBothOriginalMembers(t *testing.T) {
	s := seedAdmin(t)
	execLocal(t, s.db.DB, `INSERT INTO channels(name,direct_key) VALUES('expired guest','1:2');
				INSERT INTO channel_members(channel_id,user_id) VALUES(2,1);
				INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(2,1,'first','previous history');
				INSERT INTO friendships VALUES(1,2,true)`)
	q := &request{server: s, Context: t.Context(), user: 1, key: "a"}
	id, err := q.privateChannel("second", true)
	if err != nil || id == 2 {
		t.Fatal("reopened another person's conversation", err)
	}
	q.user, q.key = 2, "b"
	if again, err := q.privateChannel("first", true); err != nil || again != id {
		t.Fatal("lost the current conversation", err)
	}
	var visible int
	if err := s.db.QueryRow("SELECT count(*) FROM access WHERE user_id=2 AND channel_id=2").Scan(&visible); err != nil || visible != 0 {
		t.Fatal("exposed old history", err)
	}
}

func TestHiddenConversationsStayPrivate(t *testing.T) {
	s := seedAdmin(t)
	h := s.routes()
	execLocal(t, s.db.DB, `INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'first','private');
		INSERT INTO channels(name,private_group,keep_history) VALUES('general',true,true);
		INSERT INTO channel_members(channel_id,user_id) VALUES(2,1);
		INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(2,1,'first','group');
		INSERT INTO attachments VALUES(2,'secret','application/octet-stream',x'01')`)
	apply := func(name string) {
		t.Helper()
		if w := postJSON(h, "settings", "first", map[string]any{"changes": preset(name), "version": s.version, "reviewed": true, "endGuests": true}); w.Code != 200 {
			t.Fatal(w.Body)
		}
	}
	apply("IRC")
	if w := postJSON(h, "part", "first", map[string]any{"channel": 2}); w.Code == 200 {
		t.Fatal("parted hidden private group")
	}
	if w := postJSON(h, "channels/1/messages", "first", map[string]any{"body": "hidden"}); w.Code == 200 {
		t.Fatal("posted to hidden Community")
	}
	if err := s.cleanupOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow("SELECT count(*) FROM access").Scan(&n); err != nil || n != 0 {
		t.Fatal("membership exposed", n, err)
	}
	apply("Classic")
	if err := s.db.QueryRow("SELECT count(*) FROM messages INNER JOIN access USING(channel_id) WHERE access.user_id=1").Scan(&n); err != nil || n != 2 {
		t.Fatal("lost private history", n, err)
	}
}
