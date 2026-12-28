package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type operation struct {
	Action string `json:"action"`
	Status string `json:"status"`
	Backup string `json:"backup,omitempty"`
}

type storageRequest struct {
	Action, Target, Backup, Version, Password, Confirm string
	Directory, Messages, SQLite                        bool
}

func (q *request) storageStatus() (map[string]any, error) {
	c := q.control
	info := map[string]any{"primary": c.Primary, "sqlite": c.SQLite, "busy": q.moving}
	var targets, destinations []string
	for name := range profiles {
		if configured(name) && name != c.Primary {
			destinations = append(destinations, name)
			if name != defaultExport && name != c.Export {
				targets = append(targets, name)
			}
		}
	}
	if c.SQLite {
		targets = append(targets, localPrimary)
	}
	sort.Strings(targets)
	sort.Strings(destinations)
	if q.may(cacheSection) {
		info["directory"], info["messages"] = c.DirectoryCache, c.MessageCache
		info["cacheUnavailable"] = (c.DirectoryCache || c.MessageCache) && q.reads == nil
	}
	if q.may(exportSection) {
		info["export"], info["exportStatus"], info["destinations"] = c.Export, q.export.message(), destinations
	}
	if q.may(backupSection) {
		info["job"] = q.job
	}
	if c.admin(q.key) {
		info["targets"] = targets
		backups, err := q.backups()
		if err != nil {
			return nil, err
		}
		info["backups"] = backups
	}
	return info, nil
}

func (q *request) storageAction() (any, error) {
	var input storageRequest
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if err := q.current(input.Version); err != nil {
		return nil, err
	}
	next := q.control.clone()
	actor, err := q.actor()
	if err != nil {
		return nil, err
	}
	switch input.Action {
	case "cache":
		if !q.may(cacheSection) {
			return nil, forbidden
		}
		if !q.db.pg || !next.SQLite {
			return nil, invalid("Select PostgreSQL and enable SQLite before using read caches.")
		}
		next.DirectoryCache, next.MessageCache = input.Directory, input.Messages
		input.Target = ""
	case "sqlite":
		if !next.admin(q.key) {
			return nil, forbidden
		}
		if !input.SQLite && (!q.db.pg || next.DirectoryCache || next.MessageCache) {
			return nil, invalid("First move to a working PostgreSQL primary and turn both caches off.")
		}
		next.SQLite = input.SQLite
		input.Target = ""
	case "export":
		if !q.may(exportSection) {
			return nil, forbidden
		}
		if q.db.pg || (input.Target != "" && !configured(input.Target)) {
			return nil, invalid("Export requires a SQLite primary and an Operator-approved destination.")
		}
		next.Export = input.Target
	case "backup", "switch", "restore":
		if input.Action == "backup" {
			if !q.may(backupSection) {
				return nil, forbidden
			}
			input.Target = ""
		} else {
			if !next.admin(q.key) {
				return nil, forbidden
			}
			if err = q.limitAuth(); err != nil {
				return nil, err
			}
			if input.Target == next.Primary && input.Target != localPrimary || input.Target == defaultExport || input.Target == next.Export ||
				(input.Target == localPrimary && !next.SQLite) || input.Target != localPrimary && !configured(input.Target) {
				return nil, invalid("Choose a separate, prepared destination. Old stores will not be overwritten.")
			}
			if input.Action == "switch" && input.Target == next.Primary {
				return nil, invalid("Choose a different primary.")
			}
			if input.Action == "restore" && !snapshotName.MatchString(input.Backup) {
				return nil, invalid("Choose a recovery point.")
			}
			if input.Confirm != strings.ToUpper(input.Action) {
				return nil, invalid("Type the confirmation exactly as shown.")
			}
			_, password, err := adminLogin(q, q.db, q.key)
			if err != nil || bcrypt.CompareHashAndPassword(password, []byte(input.Password)) != nil {
				return nil, invalid("Verify your ChaiM Admin password.")
			}
		}
		next.Audit = record(next.Audit, actor, "Requested "+input.Action+" "+input.Target)
		if err = q.saveControl(next); err != nil {
			return nil, err
		}
		q.moving = true
		q.job = operation{Action: input.Action, Status: "Preparing and verifying"}
		input.Password = ""
		go q.server.runOperation(input, q.key)
		return true, nil
	default:
		return nil, invalid("Unknown storage action.")
	}
	if input.Confirm != "APPLY" {
		return nil, invalid("Review this storage change before applying.")
	}
	next.Audit = record(next.Audit, actor, "Changed "+input.Action+" "+input.Target)
	if input.Action == "cache" {
		if err = q.configureCache(next); err != nil {
			log.Printf("Read cache configuration failed (%T)", err)
			return nil, problem{500, "Could not change the local cache. Check private storage and refresh status."}
		}
	}
	if err = q.saveControl(next); err != nil {
		if input.Action == "cache" {
			if restoreErr := q.configureCache(q.control); restoreErr != nil {
				log.Printf("Read cache recovery failed (%T)", restoreErr)
				return nil, problem{500, "Could not restore the local cache. Check private storage and refresh status."}
			}
		}
		return nil, err
	}
	if input.Action == "export" {
		q.restartExport()
	}
	return true, nil
}

func (s *server) runOperation(input storageRequest, key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	backup, err := s.transferStore(ctx, input, key)
	s.gate.Lock()
	defer s.gate.Unlock()
	s.job.Backup = backup
	s.moving = false
	s.job.Status = "Completed"
	if err != nil {
		s.job.Status = "Failed before switching. Check the connection, available space and prepared target."
		var p problem
		if errors.As(err, &p) {
			s.job.Status = "Failed: " + p.message
		}
		log.Printf("Database %s failed (%T)", input.Action, err)
	}
	s.announce()
}

// Backups are private, streaming records, not a live database copy. The
// checksum covers the header and all records, including binary attachments.
var snapshotName = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z-[0-9a-f]{64}\.backup$`)

type backupHeader struct {
	Installation string
	Flags        features
}
type backupRow struct {
	Table  string
	Values []any
}

func (s *server) backupDir() string {
	return filepath.Join(s.root, "control", "backups")
}

func (s *server) backups() ([]string, error) {
	entries, err := os.ReadDir(s.backupDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	names := []string{}
	for _, entry := range entries {
		if entry.Type().IsRegular() && snapshotName.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	slices.Reverse(names)
	return names, nil
}

func (t exportTable) columns() string {
	if t.fields == "" {
		return t.keys
	}
	return t.keys + "," + t.fields
}

func (t exportTable) volatile() bool {
	return t.name == "sessions" || t.name == "nickname_claims"
}

type visitRow func(exportTable, []any) error

func walk(ctx context.Context, tx *transaction, includeSessions bool, visit visitRow) error {
	for _, table := range exportTables {
		if !includeSessions && table.volatile() {
			continue
		}
		if err := scanTable(ctx, tx, table, table.columns(), visit); err != nil {
			return err
		}
	}
	return nil
}

func scanTable(ctx context.Context, tx *transaction, t exportTable, columns string, visit visitRow) error {
	rows, err := tx.QueryContext(ctx, "SELECT "+columns+" FROM "+t.name+" ORDER BY "+t.keys)
	if err != nil {
		return err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return err
	}
	for rows.Next() {
		values, err := scanValues(rows, names)
		if err != nil {
			return err
		}
		if err = visit(t, values); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *server) snapshot(ctx context.Context, db *store, c installation, f features, stage visitRow) (string, error) {
	dir := s.backupDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, ".incomplete-")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	sum := sha256.New()
	enc := json.NewEncoder(io.MultiWriter(file, sum))
	if err = enc.Encode(backupHeader{c.ID, f}); err != nil {
		return "", err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	at := time.Now().UTC().Format("20060102T150405Z")
	err = walk(ctx, tx, stage != nil, func(t exportTable, values []any) error {
		if !t.volatile() {
			if err := enc.Encode(backupRow{t.name, values}); err != nil {
				return err
			}
		}
		if stage != nil {
			return stage(t, values)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if err = tx.Commit(); err != nil {
		return "", err
	}
	if err = file.Sync(); err != nil {
		return "", err
	}
	if err = file.Close(); err != nil {
		return "", err
	}
	name := at + "-" + hex.EncodeToString(sum.Sum(nil)) + ".backup"
	if err = os.Rename(file.Name(), filepath.Join(dir, name)); err != nil {
		return "", err
	}
	return name, nil
}

var badSnapshot = invalid("Invalid or incomplete backup, or a backup from a different installation.")

func (s *server) readBackup(name, id string, stage visitRow) (features, error) {
	if !snapshotName.MatchString(name) {
		return nil, badSnapshot
	}
	file, err := os.Open(filepath.Join(s.backupDir(), name))
	if err != nil {
		return nil, badSnapshot
	}
	defer file.Close()
	sum := sha256.New()
	dec := json.NewDecoder(bufio.NewReader(io.TeeReader(file, sum)))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	var header backupHeader
	if dec.Decode(&header) != nil || header.Installation != id || validateFlags(addNewSwitches(header.Flags)) != nil {
		return nil, badSnapshot
	}
	tables := map[string]exportTable{}
	for _, t := range exportTables {
		if !t.volatile() {
			tables[t.name] = t
		}
	}
	for {
		var row backupRow
		err = dec.Decode(&row)
		if errors.Is(err, io.EOF) {
			break
		}
		t, ok := tables[row.Table]
		if err == nil && ok {
			switch {
			case t.name == "users" && len(row.Values) == strings.Count(t.columns(), ",")-len(newUserFields)+1:
				created := row.Values[len(row.Values)-1]
				values := append([]any{}, row.Values[:len(row.Values)-1]...)
				values = append(values, newUserFields...)
				row.Values = append(values, created)
			case t.name == "communities" && len(row.Values) == strings.Count(t.columns(), ",")-len(newCommunityFields)+1:
				row.Values = append(row.Values, newCommunityFields...)
			case t.name == "messages" && len(row.Values) == strings.Count(t.columns(), ",")-len(newMessageFields)+1:
				row.Values = append(row.Values, newMessageFields...)
			}
		}
		if err != nil || !ok || len(row.Values) != 1+strings.Count(t.columns(), ",") {
			return nil, badSnapshot
		}
		for i, column := range strings.Split(t.columns(), ",") {
			switch v := row.Values[i].(type) {
			case json.Number:
				row.Values[i], err = v.Int64()
			case string:
				if column == "password" || column == "content" {
					row.Values[i], err = base64.StdEncoding.DecodeString(v)
				}
			}
			if err != nil {
				return nil, badSnapshot
			}
		}
		if err = stage(t, row.Values); err != nil {
			return nil, err
		}
	}
	if !strings.HasSuffix(name, "-"+hex.EncodeToString(sum.Sum(nil))+".backup") {
		return nil, badSnapshot
	}
	return header.Flags, nil
}

type rowMark struct {
	keys []any
	sum  [32]byte
}
type manifest map[string]map[string]rowMark

func mark(t exportTable, values []any) (string, rowMark, error) {
	keys := slices.Clone(values[:1+strings.Count(t.keys, ",")])
	key, err := json.Marshal(keys)
	if err != nil {
		return "", rowMark{}, err
	}
	// PostgreSQL can return a different textual precision for the same instant.
	normal := slices.Clone(values)
	for i, name := range strings.Split(t.columns(), ",") {
		switch name {
		case "created", "joined", "expires", "queued_until":
			if text, ok := normal[i].(string); ok {
				instant, err := time.Parse("2006-01-02 15:04:05", text)
				if err != nil {
					return "", rowMark{}, badSnapshot
				}
				normal[i] = instant.UnixMicro()
			}
		}
	}
	raw, err := json.Marshal(normal)
	return string(key), rowMark{keys, sha256.Sum256(raw)}, err
}

func (t exportTable) where() string {
	var tests []string
	for i, column := range strings.Split(t.keys, ",") {
		tests = append(tests, column+"=?"+strconv.Itoa(i+1))
	}
	return strings.Join(tests, " AND ")
}

func (m manifest) write(ctx context.Context, tx *transaction, t exportTable, values []any, update bool) error {
	key, expected, err := mark(t, values)
	if err != nil {
		return err
	}
	var params, updates []string
	for i, column := range strings.Split(t.columns(), ",") {
		params = append(params, "?"+strconv.Itoa(i+1))
		if i >= len(expected.keys) && column != "account_key" && column != "created" && column != "conversation_key" {
			updates = append(updates, column+"=excluded."+column)
		}
	}
	cmd := "INSERT INTO " + t.name + "(" + t.columns() + ") VALUES(" + strings.Join(params, ",") + ")"
	if update && len(updates) > 0 {
		cmd += " ON CONFLICT(" + t.keys + ") DO UPDATE SET " + strings.Join(updates, ",")
	}
	rows, err := tx.QueryContext(ctx, cmd+" RETURNING "+t.columns(), values...)
	if err != nil {
		return err
	}
	defer rows.Close()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return err
		}
		return badSnapshot
	}
	stored, err := scanValues(rows, strings.Split(t.columns(), ","))
	if err != nil {
		return err
	}
	_, actual, err := mark(t, stored)
	if err != nil || expected.sum != actual.sum || rows.Next() {
		return badSnapshot
	}
	if m[t.name] == nil {
		m[t.name] = map[string]rowMark{}
	}
	m[t.name][key] = expected
	return rows.Err()
}

func (m manifest) checkCounts(ctx context.Context, tx *transaction) error {
	for _, t := range exportTables {
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM "+t.name).Scan(&count); err != nil {
			return err
		}
		if count != len(m[t.name]) {
			return badSnapshot
		}
	}
	return nil
}

// During the write pause, only transfer changes since the staged snapshot.
// Attachment bodies are immutable in ChaiM: deleting their message cascades,
// and new files have a new message ID. Never keep a collection of files in RAM.
func (m manifest) reconcile(ctx context.Context, src, dst *transaction) error {
	dirty := map[string][][]any{}
	var files []int64
	for i := len(exportTables) - 1; i >= 0; i-- {
		t := exportTables[i]
		columns := t.columns()
		if t.name == "attachments" {
			columns = "message_id"
		}
		remaining := map[string]bool{}
		err := scanTable(ctx, src, t, columns, func(t exportTable, values []any) error {
			key, current, err := mark(t, values)
			if err != nil {
				return err
			}
			remaining[key] = true
			old, exists := m[t.name][key]
			if t.name == "attachments" {
				if !exists {
					files = append(files, values[0].(int64))
				}
			} else if !exists || old.sum != current.sum {
				dirty[t.name] = append(dirty[t.name], values)
			}
			return nil
		})
		if err != nil {
			return err
		}
		for key, old := range m[t.name] {
			if !remaining[key] {
				if _, err := dst.ExecContext(ctx, "DELETE FROM "+t.name+" WHERE "+t.where(), old.keys...); err != nil {
					return err
				}
				delete(m[t.name], key)
			}
		}
	}
	for _, t := range exportTables {
		for _, values := range dirty[t.name] {
			if err := m.write(ctx, dst, t, values, true); err != nil {
				return err
			}
		}
		if t.name == "attachments" {
			for _, id := range files {
				var name, mime string
				var data []byte
				err := src.QueryRowContext(ctx, "SELECT filename,mime,content FROM attachments WHERE message_id=?1", id).Scan(&name, &mime, &data)
				if err != nil {
					return err
				}
				if err = m.write(ctx, dst, t, []any{id, name, mime, data}, false); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func prepareTarget(ctx context.Context, tx *transaction, next *installation) error {
	lock := ""
	if tx.store.pg {
		if _, err := tx.ExecContext(ctx, "SET LOCAL TIME ZONE 'UTC'"); err != nil {
			return err
		}
		lock = " FOR UPDATE"
		var mirror bool
		if err := tx.QueryRowContext(ctx, "SELECT to_regclass('public.chaim_sync') IS NOT NULL").Scan(&mirror); err != nil {
			return err
		}
		if mirror {
			var used bool
			if err := tx.QueryRowContext(ctx, "SELECT source<>'' OR changed FROM chaim_sync FOR UPDATE").Scan(&used); err != nil {
				return err
			}
			if used {
				return invalid("This destination is a mirror or was edited. Prepare a separate empty store.")
			}
		}
	}
	var owner string
	if err := tx.QueryRowContext(ctx, "SELECT store_id,installation FROM app_meta"+lock).Scan(&next.StoreID, &owner); err != nil {
		return err
	}
	if owner != "" || (manifest{}).checkCounts(ctx, tx) != nil {
		return invalid("The selected database is not empty. Use a fresh, prepared destination.")
	}
	return nil
}

func (s *server) transferStore(ctx context.Context, input storageRequest, key string) (string, error) {
	s.gate.RLock()
	source, c, f := s.db, s.control.clone(), s.flags
	s.gate.RUnlock()
	if input.Action == "backup" {
		return s.snapshot(ctx, source, c, f, nil)
	}
	next := c.clone()
	next.Primary = input.Target
	next.Export = ""
	next.DirectoryCache, next.MessageCache = false, false
	switched := false
	var target *store
	var err error
	if next.Primary == localPrimary {
		file, err := os.CreateTemp(s.root, "chaim-*.sqlite")
		if err != nil {
			return "", err
		}
		defer func() {
			if !switched {
				if err := os.Remove(file.Name()); err != nil {
					log.Print("Could not remove the unused SQLite staging file")
				}
			}
		}()
		if err = file.Close(); err != nil {
			return "", err
		}
		next.SQLitePath = filepath.Base(file.Name())
		db, err := openStore(file.Name())
		if err != nil {
			return "", err
		}
		target = &store{DB: db}
	} else {
		target, err = openPostgres(ctx, next.Primary)
	}
	if err != nil {
		return "", err
	}
	defer func() {
		if !switched {
			target.Close()
		}
	}()
	dst, err := target.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer dst.Rollback()
	if err = prepareTarget(ctx, dst, &next); err != nil {
		return "", err
	}
	m := manifest{}
	stage := func(t exportTable, values []any) error { return m.write(ctx, dst, t, values, false) }
	var backup string
	options := f
	if input.Action == "restore" {
		options, err = s.readBackup(input.Backup, c.ID, stage)
		if err != nil {
			return "", err
		}
		backup, err = s.snapshot(ctx, source, c, f, nil)
	} else {
		backup, err = s.snapshot(ctx, source, c, f, stage)
	}
	if err != nil {
		return backup, err
	}
	if err = m.checkCounts(ctx, dst); err != nil {
		return backup, err
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	s.export.stop()
	defer func() {
		if !switched {
			s.restartExport()
		}
	}()
	src, err := source.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return backup, err
	}
	defer src.Rollback()
	if input.Action == "switch" {
		if err = m.reconcile(ctx, src, dst); err != nil {
			return backup, err
		}
		if err = m.checkCounts(ctx, dst); err != nil {
			return backup, err
		}
	}
	// A recovery point must not undo an Operator password reset or leave an
	// appointment attached to a missing account.
	next.Admins = s.control.Admins
	if !next.admin(key) || validateAdmins(ctx, dst, next) != nil {
		return backup, invalid("The current ChaiM Admin could not sign in after this operation.")
	}
	for account := range next.Admins {
		_, original, err := adminLogin(ctx, src, account)
		if err != nil {
			return backup, err
		}
		_, restored, err := adminLogin(ctx, dst, account)
		if err != nil || !slices.Equal(original, restored) {
			return backup, invalid("A ChaiM Admin is missing or their password changed. Choose a more recent recovery point.")
		}
	}
	var owner string
	if err = dst.QueryRowContext(ctx, `SELECT u.account_key FROM community_members m JOIN communities b ON b.id=m.community_id
		JOIN users u ON u.id=m.user_id WHERE b.commons AND m.role='owner'`).Scan(&owner); err != nil || !next.admin(owner) {
		return backup, invalid("Commons needs an enabled ChaiM Admin owner. Check the ownership handoff.")
	}
	staff, err := src.QueryContext(ctx, "SELECT account_key FROM users WHERE staff AND password IS NOT NULL")
	if err != nil {
		return backup, err
	}
	for staff.Next() {
		var account string
		if err = staff.Scan(&account); err != nil {
			staff.Close()
			return backup, err
		}
		if _, appointed := next.Staff[account]; !appointed {
			next.Staff[account] = true
		}
	}
	if err = staff.Err(); err != nil {
		return backup, err
	}
	if err = src.Commit(); err != nil {
		return backup, err
	}
	settings, err := json.Marshal(options)
	if err != nil {
		return backup, err
	}
	audit, err := json.Marshal(s.history)
	if err != nil {
		return backup, err
	}
	if err = requireChange(dst.ExecContext(ctx, `UPDATE app_meta SET installation=?1,options=?2,audit=?3 WHERE installation=''`,
		next.ID, string(settings), string(audit))); err != nil {
		return backup, err
	}
	if err = s.closeRooms(ctx); err != nil {
		return backup, err
	}
	if err = dst.Commit(); err != nil {
		return backup, err
	}
	next.Audit = record(next.Audit, "ChaiM", "Completed "+input.Action+" to "+next.Primary)
	if err = s.saveControl(next); err != nil {
		return backup, err
	}
	s.db, s.flags = target, options
	switched = true
	if err = s.configureCache(next); err != nil {
		log.Print("Could not remove the previous disposable cache")
	}
	if err = source.Close(); err != nil {
		log.Print("Could not close the previous database connection")
	}
	return backup, nil
}
