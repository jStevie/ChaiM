package main

import (
	"context"
	"log"
	"time"
)

func (s *server) cleanup(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.gate.Lock()
			if s.db != nil && s.control.Ready {
				attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
				if err := s.cleanupOnce(attempt); err != nil {
					log.Printf("session cleanup failed (%T)", err)
				}
				cancel()
				if s.reads != nil {
					s.reads.expire(ctx)
				}
			}
			s.gate.Unlock()
		}
	}
}

func (s *server) cleanupOnce(ctx context.Context) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires<=datetime('now','subsec')")
	if err != nil {
		return err
	}
	expired, err := result.RowsAffected()
	if err != nil {
		return err
	}
	queries := []string{
		"DELETE FROM messages WHERE queued_until IS NOT NULL AND queued_until<=datetime('now','subsec')",
		"DELETE FROM nickname_claims WHERE expires<=datetime('now','subsec')",
		"DELETE FROM users WHERE password IS NULL AND NOT EXISTS(SELECT 1 FROM sessions WHERE sessions.user_id=users.id)",
	}
	if s.flags["standalone"] {
		queries = append(queries,
			`DELETE FROM channels AS c WHERE NOT c.registered AND c.direct_key IS NULL AND c.community_id IS NULL AND NOT c.private_group
				AND NOT EXISTS(SELECT 1 FROM channel_members m WHERE m.channel_id=c.id)`,
			`DELETE FROM messages AS m WHERE m.queued_until IS NULL AND m.channel_id IN (SELECT c.id FROM channels c
				WHERE c.registered AND c.direct_key IS NULL AND c.community_id IS NULL AND NOT c.private_group
				AND NOT c.keep_history AND NOT EXISTS(SELECT 1 FROM channel_members x WHERE x.channel_id=c.id))`)
	}
	for _, query := range queries {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	if expired > 0 && s.flags["calls"] {
		return s.revalidateCalls(ctx, s.db, s.flags, false)
	}
	return nil
}
