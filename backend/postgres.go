package main

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

const localPrimary = "SQLite"
const defaultExport = "Supabase export"
const restrictedRole = `SELECT current_user='chaim_app' AND NOT rolsuper AND NOT rolbypassrls
	AND NOT rolcreatedb AND NOT rolcreaterole AND NOT rolreplication
	AND NOT has_schema_privilege('public','CREATE')
	AND NOT has_column_privilege('public.users','staff','UPDATE')
	AND NOT has_column_privilege('public.users','staff','INSERT')
	FROM pg_roles WHERE rolname=current_user`

// The browser only ever sees the labels, never a URL or an arbitrary host.
var profiles = map[string]string{
	defaultExport:      "DATABASE_URL",
	"Supabase":         "CHAIM_SUPABASE_URL",
	"Local PostgreSQL": "CHAIM_LOCAL_URL",
	"PostgreSQL":       "CHAIM_POSTGRES_URL",
	"Azure PostgreSQL": "CHAIM_AZURE_URL",
	"AWS PostgreSQL":   "CHAIM_AWS_URL",
	"Google Cloud SQL": "CHAIM_GOOGLE_URL",
}

func configured(name string) bool {
	return profiles[name] != "" && os.Getenv(profiles[name]) != ""
}

func postgresUnavailable(err error) bool {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return strings.HasPrefix(pg.Code, "08") || pg.Code == "57P01" || pg.Code == "57P02" || pg.Code == "57P03"
	}
	var network net.Error
	return errors.As(err, &network) || errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) || pgconn.SafeToRetry(err)
}

func openPostgres(ctx context.Context, name string) (*store, error) {
	if name == defaultExport || !configured(name) {
		return nil, invalid("The Operator must configure this primary connection first.")
	}
	cfg, err := exportConfig(os.Getenv(profiles[name]))
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.ConnectTimeout = 4 * time.Second
	db := &store{stdlib.OpenDB(*cfg.ConnConfig), true}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(3)
	var ok bool
	err = db.QueryRowContext(ctx, restrictedRole).Scan(&ok)
	if err != nil || !ok {
		db.Close()
		if postgresUnavailable(err) {
			return nil, reconnecting
		}
		if err != nil {
			return nil, invalid("Check the prepared PostgreSQL database and restricted login.")
		}
		return nil, errSyncRole
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*)=3 FROM information_schema.columns
		WHERE table_schema='public' AND table_name='messages' AND column_name IN ('reply_to','mentions','pinned')`).Scan(&ok); err != nil || !ok {
		db.Close()
		if postgresUnavailable(err) {
			return nil, reconnecting
		}
		return nil, errUpgrade
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*)=2 FROM information_schema.columns
		WHERE table_schema='public' AND table_name='users' AND column_name IN ('presence','status')`).Scan(&ok); err != nil || !ok {
		db.Close()
		if postgresUnavailable(err) {
			return nil, reconnecting
		}
		return nil, errUpgrade
	}
	if err = db.QueryRowContext(ctx, `SELECT count(*)=2 FROM information_schema.columns
		WHERE table_schema='public' AND table_name='communities' AND column_name IN ('description','listed')`).Scan(&ok); err != nil || !ok {
		db.Close()
		if postgresUnavailable(err) {
			return nil, reconnecting
		}
		return nil, errUpgrade
	}
	if err = db.QueryRowContext(ctx, `SELECT to_regclass('public.account_invites') IS NOT NULL`).Scan(&ok); err != nil || !ok {
		db.Close()
		if postgresUnavailable(err) {
			return nil, reconnecting
		}
		return nil, errUpgrade
	}
	return db, nil
}

var errUpgrade = problem{400, "An administrator must apply backend/upgrade.sql to this PostgreSQL database."}

// Shared statements use numbered parameters (including repeated and out-of-order
// ones). Translate only these fixed expressions, never values supplied by users.
var parameters = regexp.MustCompile(`\?([0-9]+)`)
var postgresTime = strings.NewReplacer(
	"datetime('now','subsec')", "clock_timestamp()",
	"datetime('now','+2 minutes','subsec')", "clock_timestamp()+interval '2 minutes'",
	"datetime('now','+7 days','subsec')", "clock_timestamp()+interval '7 days'",
	"datetime('now',?4,'subsec')", "clock_timestamp()+?4::interval",
	"datetime('now',nullif(?5,''),'subsec')", "clock_timestamp()+nullif(?5,'')::interval",
	"datetime('now',CASE WHEN guest THEN '+2 minutes' ELSE '+7 days' END,'subsec')",
	"clock_timestamp()+CASE WHEN guest THEN interval '2 minutes' ELSE interval '7 days' END",
	"max(reads.last_id,excluded.last_id)", "greatest(reads.last_id,excluded.last_id)",
)

func (db *store) statement(query string) string {
	if !db.pg {
		return query
	}
	return parameters.ReplaceAllString(postgresTime.Replace(query), `$$$1`)
}
