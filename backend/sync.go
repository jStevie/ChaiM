package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errSyncConflict = errors.New("destination has independent changes or belongs to another SQLite store")
var errSyncRole = errors.New("PostgreSQL requires the restricted chaim_app login")

type exportTable struct {
	name, keys, fields string
}

// Parent rows go first on insert and last on delete. Staff is deliberately
// absent: the restricted application login cannot assign that privilege.
var exportTables = []exportTable{
	{"users", "id", "account_key,username,display,bio,password,primary_nickname,enforce_identification,presence,status,created"},
	{"account_invites", "code", "created_by,used_by,expires,created"},
	{"registered_nicknames", "nickname", "user_id"},
	{"sessions", "digest", "user_id,guest,expires,created"},
	{"nickname_claims", "nickname", "user_id,expires"},
	{"communities", "id", "name,invite,commons,description,listed"},
	{"community_members", "community_id,user_id", "role"},
	{"friendships", "requester,recipient", "accepted"},
	{"channels", "id", "name,created_by,registered,keep_history,listed,direct_key,community_id,private_group,conversation_key,created"},
	{"channel_members", "channel_id,user_id", "role,joined"},
	{"messages", "id", "channel_id,user_id,author_nick,body,recipient_id,queued_until,created,edited,reply_to,mentions,pinned"},
	{"attachments", "message_id", "filename,mime,content"},
	{"reactions", "message_id,user_id,emoji", ""},
	{"reads", "channel_id,user_id", "last_id"},
}

// Backups made before replies, mentions and pins lack the last three message
// columns. Restore fills in their defaults: no reply, no mentions, unpinned.
var newUserFields = []any{"online", ""}
var newCommunityFields = []any{"", false}
var newMessageFields = []any{nil, "", false}

func (t exportTable) slots() string {
	return strings.Join([]string{"k1", "k2", "k3"}[:1+strings.Count(t.keys, ",")], ",")
}

// Triggers persist once export is enabled, even if the URL is later removed.
// Replacing a queued key gives a concurrent edit a new sequence number.
func trackChanges(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, table := range exportTables {
		for _, trigger := range []struct{ name, event, ref string }{
			{"insert", "INSERT", "NEW"},
			{"update", "UPDATE", "NEW"},
			{"rename", "UPDATE OF " + table.keys, "OLD"},
			{"delete", "DELETE", "OLD"},
		} {
			keys := trigger.ref + "." + strings.ReplaceAll(table.keys, ",", ","+trigger.ref+".")
			query := fmt.Sprintf(`CREATE TRIGGER IF NOT EXISTS sync_%[1]s_%[2]s AFTER %[3]s ON %[1]s BEGIN
				DELETE FROM sync_keys WHERE relation='%[1]s' AND (%[4]s)=(%[5]s);
				INSERT INTO sync_keys(relation,%[4]s) VALUES('%[1]s',%[5]s);
			END`, table.name, trigger.name, trigger.event, table.slots(), keys)
			if _, err := tx.ExecContext(ctx, query); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func exportConfig(databaseURL string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	user, _, _ := strings.Cut(cfg.ConnConfig.User, ".")
	if user != "chaim_app" {
		return nil, errSyncRole
	}
	cfg.MaxConns = 1
	cfg.ConnConfig.ConnectTimeout = 10 * time.Second
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	return cfg, nil
}

type exportWorker struct {
	mu     sync.Mutex
	status string
	cancel context.CancelFunc
	done   chan struct{}
}

func (worker *exportWorker) report(status string) {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	worker.status = status
}

func (worker *exportWorker) message() string {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	return worker.status
}

func (worker *exportWorker) stop() {
	if worker.cancel != nil {
		worker.cancel()
		<-worker.done
		worker.cancel = nil
	}
	worker.report("Paused")
}

func (s *server) restartExport() {
	s.export.stop()
	if !s.control.Ready || s.control.Export == "" || s.db.pg {
		return
	}
	if !configured(s.control.Export) {
		s.export.report("Paused: connection not configured")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.export.cancel = cancel
	s.export.done = make(chan struct{})
	s.export.report("Connecting")
	go s.export.loop(ctx, s.db.DB, os.Getenv(profiles[s.control.Export]))
}

func (worker *exportWorker) loop(ctx context.Context, db *sql.DB, databaseURL string) {
	defer close(worker.done)
	cfg, err := exportConfig(databaseURL)
	if err != nil {
		worker.report("Stopped: check the restricted connection")
		log.Print("Supabase export disabled: ", err, "; chat remains local")
		return
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		worker.report("Stopped: check the connection")
		log.Print("Supabase export disabled: check connection configuration")
		return
	}
	defer pool.Close()
	if err := trackChanges(ctx, db); err != nil {
		worker.report("Stopped: change tracking failed")
		log.Printf("Supabase export disabled: SQLite change tracking: %v", err)
		return
	}
	ready := false
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 5*time.Minute)
		err := exportOnce(attempt, db, pool)
		cancel()
		if ctx.Err() != nil {
			return
		}
		delay := 5 * time.Second
		switch {
		case errors.Is(err, errSyncConflict), errors.Is(err, errSyncRole):
			worker.report("Stopped: " + err.Error())
			log.Print("Supabase export stopped: ", err, "; chat remains local")
			return
		case err != nil:
			// Connection errors can include private settings; never log their text.
			reason := "check connectivity and database setup"
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				reason = "PostgreSQL error " + pgErr.Code
				if pgErr.Code == "42P01" {
					reason = "an administrator must prepare an empty destination with schema.sql and sync.sql"
				}
				if pgErr.Code == "42703" {
					reason = "an administrator must apply upgrade.sql to the destination"
				}
			}
			worker.report("Retrying: " + reason)
			log.Printf("PostgreSQL export failed (%s); chat remains local; retrying in 30s", reason)
			delay = 30 * time.Second
			ready = false
		case !ready:
			worker.report("Connected")
			log.Print("PostgreSQL export connected")
			ready = true
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func exportOnce(ctx context.Context, db *sql.DB, pool *pgxpool.Pool) error {
	remote, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer remote.Rollback(ctx)
	var owner, revision string
	var restricted, changed bool
	err = remote.QueryRow(ctx, `SELECT (`+restrictedRole+`),source,checkpoint,changed OR installation<>''
		FROM public.chaim_sync CROSS JOIN public.app_meta FOR UPDATE OF chaim_sync`).Scan(&restricted, &owner, &revision, &changed)
	if err != nil {
		return err
	}
	if !restricted {
		return errSyncRole
	}
	local, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer local.Rollback()
	var source, checkpoint, pending string
	var through int64
	err = local.QueryRowContext(ctx, `SELECT source,checkpoint,pending,
		coalesce((SELECT max(seq) FROM sync_keys),0) FROM sync_state`).Scan(&source, &checkpoint, &pending, &through)
	if err != nil {
		return err
	}
	full := owner == ""
	if changed || (!full && owner != source) {
		return errSyncConflict
	}
	if full {
		// Every other chat table references one of these roots.
		var populated bool
		err := remote.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.users)
			OR EXISTS(SELECT 1 FROM public.channels) OR EXISTS(SELECT 1 FROM public.communities)`).Scan(&populated)
		if err != nil {
			return err
		}
		if populated || revision != "" {
			return errSyncConflict
		}
	} else {
		if pending != "" && revision == pending {
			// PostgreSQL committed, but the previous acknowledgement was lost.
			return acknowledge(ctx, db)
		}
		if revision != checkpoint {
			return errSyncConflict
		}
		if through == 0 {
			return nil
		}
	}
	if _, err := remote.Exec(ctx, "SET LOCAL TIME ZONE 'UTC'"); err != nil {
		return err
	}
	if !full {
		for i := len(exportTables) - 1; i >= 0; i-- {
			if err := exportTables[i].deleteMissing(ctx, local, remote); err != nil {
				return err
			}
		}
	}
	for _, table := range exportTables {
		if err := table.copyRows(ctx, local, remote, full); err != nil {
			return err
		}
	}
	if err := local.Commit(); err != nil {
		return err
	}
	next := rand.Text()
	if _, err := db.ExecContext(ctx, "UPDATE sync_state SET pending=?1,through_seq=?2", next, through); err != nil {
		return err
	}
	if _, err := remote.Exec(ctx, `UPDATE public.chaim_sync SET source=$1,checkpoint=$2,
		changed=false,exported_at=clock_timestamp() WHERE singleton`, source, next); err != nil {
		return err
	}
	if err := remote.Commit(ctx); err != nil {
		return err
	}
	return acknowledge(ctx, db)
}

func acknowledge(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM sync_keys WHERE seq<=(SELECT through_seq FROM sync_state)"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE sync_state SET checkpoint=pending,pending='',through_seq=0"); err != nil {
		return err
	}
	return tx.Commit()
}

func (t exportTable) deleteMissing(ctx context.Context, local *sql.Tx, remote pgx.Tx) error {
	query := fmt.Sprintf(`SELECT %s FROM sync_keys WHERE relation='%s'
		AND NOT EXISTS(SELECT 1 FROM %s WHERE (%s)=(%s))`, t.slots(), t.name, t.name, t.keys, t.slots())
	var conditions []string
	for i, key := range strings.Split(t.keys, ",") {
		conditions = append(conditions, key+"=$"+strconv.Itoa(i+1))
	}
	command := "DELETE FROM public." + t.name + " WHERE " + strings.Join(conditions, " AND ")
	return transfer(ctx, local, remote, query, command)
}

func (t exportTable) copyRows(ctx context.Context, local *sql.Tx, remote pgx.Tx, full bool) error {
	columns := t.columns()
	query := "SELECT " + columns + " FROM " + t.name
	if !full {
		query += fmt.Sprintf(" JOIN sync_keys ON (%s)=(%s) WHERE relation='%s'", t.keys, t.slots(), t.name)
		if t.name == "community_members" {
			// Demote the previous Commons owner before promoting the replacement.
			query += " ORDER BY role='owner'"
		}
	}
	var args, updates []string
	for i := range strings.Split(columns, ",") {
		args = append(args, "$"+strconv.Itoa(i+1))
	}
	command := fmt.Sprintf("INSERT INTO public.%s(%s) VALUES(%s)", t.name, columns, strings.Join(args, ","))
	if !full {
		for _, field := range strings.Split(t.fields, ",") {
			if field != "" && field != "created" && field != "account_key" && field != "conversation_key" {
				updates = append(updates, field+"=excluded."+field)
			}
		}
		command += " ON CONFLICT (" + t.keys + ") DO "
		if len(updates) == 0 {
			command += "NOTHING"
		} else {
			command += "UPDATE SET " + strings.Join(updates, ",")
		}
	}
	return transfer(ctx, local, remote, query, command)
}

func transfer(ctx context.Context, local *sql.Tx, remote pgx.Tx, query, command string) error {
	rows, err := local.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return err
	}
	batch := &pgx.Batch{}
	for rows.Next() {
		values, err := scanValues(rows, columns)
		if err != nil {
			return err
		}
		batch.Queue(command, values...)
		// Do not accumulate an entire attachment history in memory.
		if batch.Len() == 100 || columns[len(columns)-1] == "content" {
			if err := remote.SendBatch(ctx, batch).Close(); err != nil {
				return err
			}
			batch = &pgx.Batch{}
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if batch.Len() == 0 {
		return nil
	}
	return remote.SendBatch(ctx, batch).Close()
}
