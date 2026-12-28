package main

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

//go:embed sqlite.sql
var sqliteSchema string

func openStore(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	// One connection can stream a WAL snapshot while chat writes on the other.
	db.SetMaxOpenConns(2)
	// Only the immediately preceding SQLite layout has unscoped channels.
	var previous bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('users'))
		AND NOT EXISTS(SELECT 1 FROM pragma_table_info('users') WHERE name='account_key')`).Scan(&previous); err != nil {
		db.Close()
		return nil, err
	}
	if previous {
		if _, err := db.Exec(`BEGIN;
			ALTER TABLE users ADD COLUMN account_key TEXT;
			UPDATE users SET account_key=lower(hex(randomblob(16)));
			ALTER TABLE channels ADD COLUMN community_id INTEGER REFERENCES communities ON DELETE CASCADE;
			ALTER TABLE channels ADD COLUMN private_group INTEGER NOT NULL DEFAULT 0;
			ALTER TABLE channels ADD COLUMN conversation_key TEXT;
			UPDATE channels SET conversation_key=lower(hex(randomblob(16)));
			DROP INDEX channel_name_unique;
			COMMIT;`); err != nil {
			db.Close()
			return nil, err
		}
	}
	// Stores created before replies, mentions and pins gain those columns.
	var unpinned bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('messages'))
		AND NOT EXISTS(SELECT 1 FROM pragma_table_info('messages') WHERE name='pinned')`).Scan(&unpinned); err != nil {
		db.Close()
		return nil, err
	}
	if unpinned {
		if _, err := db.Exec(`BEGIN;
			ALTER TABLE messages ADD COLUMN reply_to INTEGER;
			ALTER TABLE messages ADD COLUMN mentions TEXT NOT NULL DEFAULT '';
			ALTER TABLE messages ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0 CHECK (pinned IN (0,1));
			COMMIT;`); err != nil {
			db.Close()
			return nil, err
		}
	}
	// Stores created before profile presence and custom status gain both fields.
	var unstatused bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('users'))
		AND NOT EXISTS(SELECT 1 FROM pragma_table_info('users') WHERE name='presence')`).Scan(&unstatused); err != nil {
		db.Close()
		return nil, err
	}
	if unstatused {
		if _, err := db.Exec(`BEGIN;
			ALTER TABLE users ADD COLUMN presence TEXT NOT NULL DEFAULT 'online'
				CHECK (presence IN ('online','idle','focus','dnd','invisible'));
			ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT '';
			COMMIT;`); err != nil {
			db.Close()
			return nil, err
		}
	}
	// Existing Communities gain self-hosted discovery fields.
	var undiscoverable bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM pragma_table_info('communities'))
		AND NOT EXISTS(SELECT 1 FROM pragma_table_info('communities') WHERE name='listed')`).Scan(&undiscoverable); err != nil {
		db.Close()
		return nil, err
	}
	if undiscoverable {
		if _, err := db.Exec(`BEGIN;
			ALTER TABLE communities ADD COLUMN description TEXT NOT NULL DEFAULT '';
			ALTER TABLE communities ADD COLUMN listed INTEGER NOT NULL DEFAULT 0 CHECK (listed IN (0,1));
			COMMIT;`); err != nil {
			db.Close()
			return nil, err
		}
	}
	if _, err := db.Exec(sqliteSchema); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func uniqueConflict(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Code == "23505"
	}
	var sqliteErr *sqlite.Error
	return errors.As(err, &sqliteErr) && (sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE ||
		sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY)
}

type rowQuery interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type store struct {
	*sql.DB
	pg bool
}

type transaction struct {
	*sql.Tx
	store *store
}

func (db *store) BeginTx(ctx context.Context, opts *sql.TxOptions) (*transaction, error) {
	tx, err := db.DB.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &transaction{tx, db}, nil
}

func (db *store) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return db.DB.QueryRowContext(ctx, db.statement(query), args...)
}

func (db *store) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return db.DB.QueryContext(ctx, db.statement(query), args...)
}

func (db *store) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return db.DB.ExecContext(ctx, db.statement(query), args...)
}

func (tx *transaction) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return tx.Tx.QueryRowContext(ctx, tx.store.statement(query), args...)
}

func (tx *transaction) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return tx.Tx.QueryContext(ctx, tx.store.statement(query), args...)
}

func (tx *transaction) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return tx.Tx.ExecContext(ctx, tx.store.statement(query), args...)
}

func requireChange(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return forbidden
	}
	return nil
}

// SQLite returns integer flags and JSON text. Both the API and PostgreSQL
// need their original types rather than numbers and quoted JSON.
func scanValues(rows *sql.Rows, columns []string) ([]any, error) {
	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	if err := rows.Scan(dest...); err != nil {
		return nil, err
	}
	for i, name := range columns {
		if t, ok := values[i].(time.Time); ok {
			values[i] = t.UTC().Format("2006-01-02 15:04:05.000000")
		}
		switch name {
		case "identified", "enforce_identification", "guest", "staff", "direct", "registered", "keep_history", "listed", "edited", "private_group", "commons", "accepted", "outgoing", "can_send", "pinned", "mentioned":
			if _, ok := values[i].(bool); ok {
				continue
			}
			flag, ok := values[i].(int64)
			if !ok || (flag != 0 && flag != 1) {
				return nil, fmt.Errorf("invalid flag in %s", name)
			}
			values[i] = flag == 1
		case "reactions":
			text, ok := values[i].(string)
			if !ok || !json.Valid([]byte(text)) {
				return nil, errors.New("invalid reactions JSON")
			}
			values[i] = json.RawMessage(text)
		}
	}
	return values, nil
}

func (q *request) list(query string, args ...any) ([]map[string]any, error) {
	rows, err := q.db.QueryContext(q, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	list := []map[string]any{}
	for rows.Next() {
		values, err := scanValues(rows, columns)
		if err != nil {
			return nil, err
		}
		item := make(map[string]any, len(columns))
		for i, name := range columns {
			item[name] = values[i]
		}
		list = append(list, item)
	}
	return list, rows.Err()
}
