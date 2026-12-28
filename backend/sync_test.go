package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestExportKeepsEditsDuringSnapshot(t *testing.T) {
	ctx := t.Context()
	db := testStore(t, filepath.Join(t.TempDir(), "chaim.sqlite"))
	if err := trackChanges(ctx, db); err != nil {
		t.Fatal(err)
	}
	execLocal(t, db, "INSERT INTO users(username,display) VALUES('nick','Before')")
	snapshot, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Rollback()
	var through int64
	if err := snapshot.QueryRow("SELECT max(seq) FROM sync_keys").Scan(&through); err != nil {
		t.Fatal(err)
	}
	execLocal(t, db, "UPDATE users SET display='After' WHERE id=1")
	var display string
	if err := snapshot.QueryRow("SELECT display FROM users").Scan(&display); err != nil || display != "Before" {
		t.Fatalf("snapshot changed during export: %q, %v", display, err)
	}
	if err := snapshot.Commit(); err != nil {
		t.Fatal(err)
	}
	execLocal(t, db, "UPDATE sync_state SET pending='next',through_seq=?1", through)
	if err := acknowledge(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT display FROM users JOIN sync_keys ON k1=id WHERE relation='users'`).Scan(&display); err != nil || display != "After" {
		t.Fatalf("concurrent edit not queued: %q, %v", display, err)
	}
}

func TestPostgresExport(t *testing.T) {
	url := os.Getenv("CHAIM_CHECK_DATABASE")
	if url == "" {
		t.Skip("requires the isolated chaim-check storage-check service")
	}
	cfg, err := exportConfig(url)
	if err != nil || cfg.ConnConfig.Host != "database" || cfg.ConnConfig.Database != "chaim" {
		t.Fatal("expected the isolated PostgreSQL test service")
	}
	ctx := t.Context()
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal("cannot open test PostgreSQL pool")
	}
	defer pool.Close()
	check := func(condition string) {
		t.Helper()
		var ok bool
		if err := pool.QueryRow(ctx, "SELECT "+condition).Scan(&ok); err != nil || !ok {
			t.Fatalf("PostgreSQL check failed: %s (%v)", condition, err)
		}
	}
	check("(SELECT source='' AND NOT changed FROM public.chaim_sync)")
	path := filepath.Join(t.TempDir(), "chaim.sqlite")
	db := testStore(t, path)
	execLocal(t, db, `
		INSERT INTO users(id,username,display,password,staff) VALUES(10,'owner','Owner',x'00ff',true),(11,'guest','Guest',NULL,false);
		INSERT INTO registered_nicknames VALUES('owner',10);
		INSERT INTO communities(name,invite,commons) VALUES('Commons','test',true);
		INSERT INTO community_members VALUES(1,10,'owner');
		INSERT INTO friendships VALUES(10,11,true);
		INSERT INTO sessions(digest,user_id,guest,expires) VALUES(x'12ff',11,true,datetime('now','+2 minutes','subsec'));
		INSERT INTO nickname_claims VALUES('guest',11,datetime('now','+2 minutes','subsec'));
		INSERT INTO channels(id,name,created_by,registered) VALUES(20,'general',10,true);
		INSERT INTO channel_members(channel_id,user_id,role) VALUES(20,10,'owner'),(20,11,'member');
		INSERT INTO messages(id,channel_id,user_id,author_nick,body) VALUES(30,20,10,'owner','It''s local');
		INSERT INTO attachments VALUES(30,'test.bin','application/octet-stream',x'0001ff');
		INSERT INTO reactions VALUES(30,11,'like');
		INSERT INTO reads VALUES(20,11,30)`)
	if err := trackChanges(ctx, db); err != nil {
		t.Fatal(err)
	}
	if err := exportOnce(ctx, db, pool); err != nil {
		t.Fatal(err)
	}
	check(`(SELECT NOT staff AND password=decode('00ff','hex') FROM users WHERE id=10)
		AND (SELECT content=decode('0001ff','hex') FROM attachments WHERE message_id=30)
		AND (SELECT guest AND expires>now() FROM sessions WHERE digest=decode('12ff','hex'))
		AND (SELECT body='It''s local' AND NOT edited FROM messages WHERE id=30)
		AND (SELECT last_value>=30 FROM messages_id_seq)
		AND (SELECT commons FROM communities WHERE id=1)
		AND (SELECT role='owner' FROM community_members WHERE user_id=10)
		AND (SELECT accepted FROM friendships WHERE requester=10)
		AND (SELECT count(*)=1 FROM reactions) AND (SELECT count(*)=1 FROM reads)`)
	other := testStore(t, filepath.Join(t.TempDir(), "other.sqlite"))
	if err := exportOnce(ctx, other, pool); !errors.Is(err, errSyncConflict) {
		t.Fatalf("expected a conflict for an unrelated store, got %v", err)
	}

	// Simulate losing the acknowledgement after PostgreSQL committed, then
	// keep chatting while disconnected and reopen the same local file.
	execLocal(t, db, `UPDATE sync_state SET pending=checkpoint,checkpoint='';
		UPDATE users SET display='Updated' WHERE id=10;
		UPDATE nickname_claims SET nickname='renamed' WHERE nickname='guest';
		UPDATE messages SET body='Edited',edited=true WHERE id=30;
		DELETE FROM reactions WHERE message_id=30;
		INSERT INTO reactions VALUES(30,10,'love');
		INSERT INTO messages(channel_id,user_id,author_nick,body,created) VALUES(20,10,'owner','Next','invalid time')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = testStore(t, path)
	if err := exportOnce(ctx, db, pool); err != nil {
		t.Fatal(err)
	}
	if err := exportOnce(ctx, db, pool); err == nil {
		t.Fatal("expected the invalid timestamp to roll back the batch")
	}
	check(`(SELECT display='Owner' FROM users WHERE id=10) AND NOT (SELECT changed FROM chaim_sync)`)
	execLocal(t, db, `UPDATE messages SET created=datetime('now','subsec') WHERE id=31`)
	if err := exportOnce(ctx, db, pool); err != nil {
		t.Fatal(err)
	}
	check(`(SELECT display='Updated' FROM users WHERE id=10)
		AND (SELECT nickname='renamed' FROM nickname_claims) AND (SELECT emoji='love' FROM reactions)
		AND (SELECT body='Edited' AND edited FROM messages WHERE id=30) AND (SELECT count(*)=2 FROM messages)`)
	execLocal(t, db, `INSERT INTO users(id,username,display,password) VALUES(9,'next','Next',x'0102');
		UPDATE community_members SET role='member' WHERE user_id=10;
		INSERT INTO community_members VALUES(1,9,'owner');
		UPDATE community_members SET role='moderator' WHERE user_id=10`)
	if err := exportOnce(ctx, db, pool); err != nil {
		t.Fatal("Commons ownership handoff", err)
	}
	check(`(SELECT user_id=9 FROM community_members WHERE role='owner')`)
	execLocal(t, db, "DELETE FROM messages WHERE id=30; DELETE FROM users WHERE id=11")
	if err := exportOnce(ctx, db, pool); err != nil {
		t.Fatal(err)
	}
	check(`NOT EXISTS(SELECT 1 FROM attachments) AND NOT EXISTS(SELECT 1 FROM reactions)
		AND NOT EXISTS(SELECT 1 FROM sessions) AND NOT EXISTS(SELECT 1 FROM reads)
		AND (SELECT count(*)=1 FROM messages)`)
	if _, err := pool.Exec(ctx, "UPDATE messages SET body='Independent' WHERE id=31"); err != nil {
		t.Fatal(err)
	}
	execLocal(t, db, "UPDATE messages SET body='Local' WHERE id=31")
	if err := exportOnce(ctx, db, pool); !errors.Is(err, errSyncConflict) {
		t.Fatalf("expected a conflict after an independent edit, got %v", err)
	}
	check(`(SELECT body='Independent' FROM messages WHERE id=31)`)
}
