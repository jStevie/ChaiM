package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
)

type readCache struct {
	db *sql.DB
}

func (s *server) configureCache(c installation) error {
	enabled := c.DirectoryCache || c.MessageCache
	if enabled && (!c.SQLite || c.Primary == localPrimary) {
		return invalid("The read caches need a PostgreSQL primary and SQLite enabled.")
	}
	if s.reads != nil {
		if enabled {
			_, err := s.reads.db.Exec("DELETE FROM entries")
			return err
		}
		err := s.reads.db.Close()
		s.reads = nil
		if err != nil {
			return err
		}
	}
	path := filepath.Join(s.root, "control", "read-cache.sqlite")
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if !enabled {
		return nil
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec(`PRAGMA journal_mode=MEMORY; PRAGMA secure_delete=ON; PRAGMA max_page_count=17408;
		CREATE TABLE entries (name TEXT PRIMARY KEY,revision INTEGER NOT NULL,expires INTEGER NOT NULL,payload BLOB NOT NULL) STRICT`); err != nil {
		db.Close()
		return err
	}
	s.reads = &readCache{db}
	return nil
}

func (c *readCache) expire(ctx context.Context) {
	if _, err := c.db.ExecContext(ctx, "DELETE FROM entries WHERE expires<=?1", time.Now().Unix()); err != nil {
		log.Print("Could not expire local read cache")
	}
}

func (q *request) cached(name string, revision int64, load func() ([]map[string]any, error)) ([]map[string]any, error) {
	name = q.control.ID + ":" + q.control.StoreID + ":" + q.version + ":" + name
	db := q.reads.db
	var raw []byte
	var rows []map[string]any
	err := db.QueryRowContext(q, "SELECT payload FROM entries WHERE name=?1 AND revision=?2 AND expires>?3",
		name, revision, time.Now().Unix()).Scan(&raw)
	if err == nil {
		if err = json.Unmarshal(raw, &rows); err == nil {
			return rows, nil
		}
	}
	if !errors.Is(err, sql.ErrNoRows) {
		log.Print("Discarding unreadable local cache entry; reading from PostgreSQL")
	}
	rows, err = load()
	if err != nil {
		return nil, err
	}
	raw, err = json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	if len(raw) <= 512<<10 {
		if _, err = db.ExecContext(q, `INSERT OR REPLACE INTO entries VALUES(?1,?2,?3,?4);
			DELETE FROM entries WHERE name IN (SELECT name FROM entries ORDER BY expires DESC,rowid DESC LIMIT -1 OFFSET 128)`,
			name, revision, time.Now().Add(30*time.Second).Unix(), raw); err != nil {
			log.Print("Local cache write failed; serving the fresh PostgreSQL response")
		}
	}
	return rows, nil
}

func (q *request) publicDirectory() ([]map[string]any, error) {
	if !q.flags["listings"] || !q.flags["standalone"] {
		return []map[string]any{}, nil
	}
	load := func() ([]map[string]any, error) {
		return q.list(`SELECT id,name FROM channels WHERE registered AND listed AND direct_key IS NULL
			AND community_id IS NULL AND NOT private_group ORDER BY lower(name)`)
	}
	if !q.control.DirectoryCache || q.reads == nil {
		return load()
	}
	var revision int64
	if err := q.db.QueryRowContext(q, "SELECT directory_version FROM app_meta").Scan(&revision); err != nil {
		return nil, err
	}
	return q.cached("directory", revision, load)
}

func (q *request) recentMessages(channel int64, count int) ([]map[string]any, error) {
	load := func() ([]map[string]any, error) { return q.loadMessages(channel, count) }
	if !q.control.MessageCache || q.reads == nil || count > 60 {
		return load()
	}
	// A cache hit is never proof of membership. Queued messages may expire
	// without a database write, so never cache a conversation containing one.
	var revision int64
	var queued bool
	if err := q.db.QueryRowContext(q, `SELECT message_version,
		EXISTS(SELECT 1 FROM messages WHERE channel_id=?1 AND queued_until IS NOT NULL)
		FROM app_meta WHERE EXISTS(SELECT 1 FROM access WHERE user_id=?2 AND channel_id=?1)`,
		channel, q.user).Scan(&revision, &queued); err != nil {
		return nil, err
	}
	if queued {
		return load()
	}
	return q.cached(fmt.Sprintf("messages:%s:%d:%d", q.key, channel, count), revision, load)
}
