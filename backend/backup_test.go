package main

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRestoreChecksIdentityAndPreservesOldStore(t *testing.T) {
	s := seedAdmin(t)
	ctx := t.Context()
	s.control.Grants["b"] = []string{social}
	execLocal(t, s.db.DB, `INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'first','before');
		INSERT INTO attachments VALUES(1,'file','application/octet-stream',x'ffff00')`)
	name, err := s.transferStore(ctx, storageRequest{Action: "backup"}, "a")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(s.backupDir(), name))
	if err != nil || bytes.Contains(raw, []byte("sessions")) || bytes.Contains(raw, []byte("Admins")) || bytes.Contains(raw, []byte("Grants")) {
		t.Fatal("private controls included", err)
	}
	restore := storageRequest{Action: "restore", Target: localPrimary, Backup: name}
	old := s.control.SQLitePath
	delete(s.control.Grants, "b")
	execLocal(t, s.db.DB, `UPDATE messages SET body='after'`)
	if _, err = s.transferStore(ctx, restore, "c"); err == nil || s.control.SQLitePath != old {
		t.Fatal("restore without admin authorization")
	}
	s.control.Admins = map[string]bool{"b": true}
	if _, err = s.transferStore(ctx, restore, "b"); err == nil || s.control.SQLitePath != old {
		t.Fatal("restored wrong Commons authority")
	}
	s.control.Admins = map[string]bool{"a": true}
	safety, err := s.transferStore(ctx, restore, "a")
	if err != nil || safety == "" || safety == name {
		t.Fatal("restore or safety snapshot failed", err)
	}
	var ok bool
	err = s.db.QueryRow(`SELECT (SELECT body='before' FROM messages) AND (SELECT content=x'ffff00' FROM attachments)
		AND NOT EXISTS(SELECT 1 FROM sessions)`).Scan(&ok)
	if err != nil || !ok || len(s.control.Grants) > 0 {
		t.Fatal("incorrect recovery point", err)
	}
	prior := testStore(t, filepath.Join(s.root, old))
	if err = prior.QueryRow("SELECT body='after' FROM messages").Scan(&ok); err != nil || !ok {
		t.Fatal("previous database changed", err)
	}
	if err = os.WriteFile(filepath.Join(s.backupDir(), name), raw[:len(raw)-2], 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.transferStore(ctx, restore, "a"); !errors.Is(err, badSnapshot) {
		t.Fatalf("corruption not refused: %v", err)
	}
	if _, err = s.transferStore(ctx, storageRequest{Action: "switch", Target: "Unconfigured"}, "a"); err == nil {
		t.Fatal("invalid switch")
	}
}

func TestRestoreCannotReverseAnotherAdminRecovery(t *testing.T) {
	s := seedAdmin(t)
	ctx := t.Context()
	if _, err := s.operator(ctx, []string{"appoint", "second"}); err != nil {
		t.Fatal(err)
	}
	name, err := s.transferStore(ctx, storageRequest{Action: "backup"}, "a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.operator(ctx, []string{"recover", "second"}); err != nil {
		t.Fatal(err)
	}
	previous := s.control.StoreID
	_, err = s.transferStore(ctx, storageRequest{Action: "restore", Target: localPrimary, Backup: name}, "a")
	if err == nil || previous != s.control.StoreID {
		t.Fatal("an old password was restored for an appointed Admin")
	}
	if files, err := filepath.Glob(filepath.Join(s.root, "chaim-*.sqlite*")); err != nil || len(files) != 0 {
		t.Fatal("abandoned staging files", files, err)
	}
}

func TestMoveReconcilesConcurrentChanges(t *testing.T) {
	ctx := t.Context()
	s := seedAdmin(t)
	execLocal(t, s.db.DB, `INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,1,'first','old'),(1,1,'first','gone');
		INSERT INTO attachments VALUES(2,'remove','application/octet-stream',x'ff')`)
	target := &store{DB: testStore(t, filepath.Join(t.TempDir(), "other.sqlite"))}
	tx, err := target.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	m := manifest{}
	_, err = s.snapshot(ctx, s.db, s.control, s.flags, func(table exportTable, values []any) error {
		return m.write(ctx, tx, table, values, false)
	})
	if err != nil {
		t.Fatal(err)
	}
	execLocal(t, s.db.DB, `DELETE FROM messages WHERE id=2; UPDATE messages SET body='edited' WHERE id=1;
		INSERT INTO messages(channel_id,user_id,author_nick,body) VALUES(1,2,'second','during');
		INSERT INTO attachments VALUES(3,'new','application/octet-stream',x'00ff')`)
	src, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer src.Rollback()
	if err = m.reconcile(ctx, src, tx); err != nil {
		t.Fatal(err)
	}
	var ok bool
	err = tx.QueryRow(`SELECT (SELECT count(*)=2 FROM messages) AND (SELECT body='edited' FROM messages WHERE id=1)
		AND (SELECT message_id=3 AND content=x'00ff' FROM attachments)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("missing final changes", err)
	}
}
