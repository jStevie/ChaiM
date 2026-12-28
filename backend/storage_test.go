package main

import (
	"bytes"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func testStore(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func execLocal(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestExistingSQLiteKeepsIRCAndIdentities(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	root := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(root, "chaim.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	execLocal(t, db, `CREATE TABLE users(id INTEGER PRIMARY KEY,username TEXT,display TEXT,password BLOB);
		CREATE TABLE channels(id INTEGER PRIMARY KEY,name TEXT,created_by INTEGER,registered INTEGER,
			keep_history INTEGER,listed INTEGER,direct_key TEXT);
		CREATE UNIQUE INDEX channel_name_unique ON channels(lower(name)) WHERE direct_key IS NULL;
		INSERT INTO users VALUES(4,'existing','Existing',NULL);
		INSERT INTO channels VALUES(9,'general',4,1,1,0,NULL)`)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	var before string
	for range 2 {
		s := &server{}
		if err = s.initialize(t.Context(), root); err != nil {
			t.Fatal(err)
		}
		var keys string
		var profile bool
		err = s.db.QueryRow(`SELECT account_key||conversation_key,u.presence='online' AND u.status=''
			FROM users u JOIN channels c ON c.created_by=u.id WHERE c.id=9`).Scan(&keys, &profile)
		if err != nil || keys == "" || !profile || before != "" && keys != before || !s.flags["guests"] || s.flags["communities"] || s.control.Ready {
			t.Fatal("existing installation was reset", err)
		}
		before = keys
		s.db.Close()
	}
}

func TestEarlierMessagesGainReplyMentionAndPinColumns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chaim.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	execLocal(t, db, `CREATE TABLE messages(id INTEGER PRIMARY KEY,channel_id INTEGER NOT NULL,user_id INTEGER,
			author_nick TEXT NOT NULL,body TEXT NOT NULL,recipient_id INTEGER,queued_until TEXT,
			created TEXT NOT NULL DEFAULT (datetime('now','subsec')),edited INTEGER NOT NULL DEFAULT 0) STRICT;
		INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'first','kept')`)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err = testStore(t, path).QueryRow(`SELECT body='kept' AND reply_to IS NULL AND mentions='' AND NOT pinned
		FROM messages`).Scan(&ok); err != nil || !ok {
		t.Fatal("earlier message not upgraded", err)
	}
}

func TestLocalChatSurvivesRestartAndEnforcesAccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "chaim.sqlite")
	db := testStore(t, path)
	execLocal(t, db, `
		INSERT INTO users(username,display) VALUES('member','Member'),('other','Other');
		INSERT INTO channels(name,created_by) VALUES('general',1);
		INSERT INTO channel_members(channel_id,user_id) VALUES(1,1);
		INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'member','File');
		INSERT INTO attachments VALUES(1,'test.bin','application/octet-stream',x'00ff42')`)
	execLocal(t, db, `INSERT INTO sessions(digest,user_id,guest,expires)
		VALUES(?1,1,true,datetime('now','+2 minutes','subsec')),(?2,2,true,datetime('now','+2 minutes','subsec'))`,
		digest("member"), digest("other"))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	s := &server{db: &store{DB: testStore(t, path)}, control: installation{Ready: true}, flags: preset("IRC")}
	handler := s.routes()
	for _, test := range []struct {
		session string
		status  int
	}{{"member", 200}, {"other", 404}, {"missing", 401}} {
		r := httptest.NewRequest("GET", "/api/files/1", nil)
		r.AddCookie(&http.Cookie{Name: sessionName, Value: test.session})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != test.status || (w.Code == 200 && !bytes.Equal(w.Body.Bytes(), []byte{0, 255, 66})) {
			t.Errorf("%s download: status %d, body %q", test.session, w.Code, w.Body)
		}
	}
}

func TestSQLiteCleanupPreservesRegisteredHistory(t *testing.T) {
	db := testStore(t, filepath.Join(t.TempDir(), "chaim.sqlite"))
	execLocal(t, db, `
		INSERT INTO users(username,display,password) VALUES('owner','Owner',x'01'),('guest','Guest',NULL);
		INSERT INTO sessions(digest,user_id,guest,expires) VALUES(x'02',2,true,datetime('now','-1 minute','subsec'));
		INSERT INTO nickname_claims VALUES('guest',2,datetime('now','-1 minute','subsec'));
		INSERT INTO channels(name,created_by,registered,keep_history)
			VALUES('saved',1,true,true),('temporary',2,false,false);
		INSERT INTO channel_members(channel_id,user_id) VALUES(2,2);
		INSERT INTO messages(channel_id,user_id,author_nick,body,queued_until)
			VALUES(1,2,'guest','kept',NULL),(2,2,'guest','gone',NULL),
			(1,1,'owner','expired',datetime('now','-1 minute','subsec'));
		INSERT INTO attachments VALUES(2,'expired.bin','application/octet-stream',x'01')`)
	if err := (&server{db: &store{DB: db}, flags: preset("IRC")}).cleanupOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err := db.QueryRow(`SELECT (SELECT count(*) FROM users)=1 AND (SELECT count(*) FROM channels)=1
		AND (SELECT count(*) FROM messages)=1 AND (SELECT user_id IS NULL AND body='kept' FROM messages)
		AND NOT EXISTS(SELECT 1 FROM attachments) AND NOT EXISTS(SELECT 1 FROM nickname_claims)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("unexpected state after guest expiry: %v (err=%v)", ok, err)
	}
}
