package main

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

func (q *request) message() (string, int64, error) {
	var input struct {
		Body    string
		ReplyTo int64
	}
	if err := q.decode(&input); err != nil {
		return "", 0, err
	}
	body := strings.TrimSpace(input.Body)
	if strings.HasPrefix(body, "/") {
		return "", 0, invalid("Commands cannot be posted as chat messages.")
	}
	if body == "" || utf8.RuneCountInString(body) > 4000 {
		return "", 0, invalid("Send a message of 1-4000 characters.")
	}
	return body, input.ReplyTo, nil
}

func (q *request) send() (any, error) {
	if strings.HasPrefix(q.r.Header.Get("Content-Type"), "multipart/form-data") {
		return q.upload()
	}
	body, replyTo, err := q.message()
	if err != nil {
		return nil, err
	}
	return q.post(q.id(), body, nil, replyTo)
}

var mentionPattern = regexp.MustCompile(`(?:^|[^\w@])@([A-Za-z0-9_]{1,24})`)

// Mentions are stored as ",3,7," so a person's mentions match ",<id>,".
// Only people who can open the conversation are recorded.
func (q *request) mentions(tx *transaction, channel int64, body string) (string, error) {
	if !q.flags["mentions"] {
		return "", nil
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, match := range mentionPattern.FindAllStringSubmatch(body, -1) {
		name := strings.ToLower(match[1])
		if seen[name] || len(seen) == 20 {
			continue
		}
		seen[name] = true
		var id int64
		err := tx.QueryRowContext(q, `SELECT a.user_id FROM access a JOIN users u ON u.id=a.user_id
			WHERE a.channel_id=?1 AND u.username=?2`, channel, name).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return "", err
		}
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	if len(ids) == 0 {
		return "", nil
	}
	return "," + strings.Join(ids, ",") + ",", nil
}

func (q *request) post(channel int64, body string, file *attachment, replyTo int64) (int64, error) {
	if replyTo != 0 && !q.flags["replies"] {
		return 0, invalid("Replies are turned off.")
	}
	recipient, expiry, err := q.directRecipient(channel)
	if err != nil {
		return 0, err
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if replyTo != 0 {
		var found bool
		if err = tx.QueryRowContext(q, `SELECT EXISTS(SELECT 1 FROM messages WHERE id=?1 AND channel_id=?2
			AND (queued_until IS NULL OR queued_until>datetime('now','subsec')))`, replyTo, channel).Scan(&found); err != nil {
			return 0, err
		}
		if !found {
			return 0, invalid("The message you replied to is no longer available.")
		}
	}
	mentioned, err := q.mentions(tx, channel, body)
	if err != nil {
		return 0, err
	}
	var id int64
	err = tx.QueryRowContext(q, `INSERT INTO messages(channel_id,user_id,author_nick,body,recipient_id,queued_until,reply_to,mentions)
		SELECT a.channel_id,a.user_id,u.username,?1,nullif(?4,0),datetime('now',nullif(?5,''),'subsec'),nullif(?6,0),?7
		FROM access a JOIN users u ON u.id=a.user_id
		WHERE a.user_id=?2 AND a.channel_id=?3 AND a.can_send RETURNING id`,
		body, q.user, channel, recipient, expiry, replyTo, mentioned).Scan(&id)
	if err != nil {
		return 0, err
	}
	if file != nil {
		if _, err = tx.ExecContext(q, `INSERT INTO attachments(message_id,filename,mime,content)
			VALUES(?1,?2,?3,?4)`, id, file.name, file.mime, file.data); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	q.notifyChannel(channel, q.user)
	return id, nil
}

func (q *request) directRecipient(channel int64) (int64, string, error) {
	var recipient int64
	var guest bool
	var direct bool
	err := q.db.QueryRowContext(q, `SELECT c.direct_key IS NOT NULL,coalesce(m.user_id,0),u.password IS NULL
		FROM channels c JOIN access a ON a.channel_id=c.id AND a.user_id=?2
		LEFT JOIN channel_members m ON m.channel_id=c.id AND m.user_id<>?2 AND c.direct_key IS NOT NULL
		LEFT JOIN users u ON u.id=m.user_id WHERE c.id=?1`, channel, q.user).Scan(&direct, &recipient, &guest)
	if err != nil {
		return 0, "", err
	}
	if !direct {
		return 0, "", nil
	}
	if recipient == 0 {
		return 0, "", invalid("The other participant is no longer available.")
	}
	if err = q.allowDM(q.db, recipient); err != nil {
		return 0, "", err
	}
	score, err := q.cache.ZScore(q, "online", fmt.Sprint(recipient)).Result()
	if err == nil && time.Since(time.Unix(int64(score), 0)) < 45*time.Second {
		return recipient, "", nil
	}
	if err != nil && !errors.Is(err, redis.Nil) {
		return 0, "", err
	}
	if !q.flags["offline"] {
		return 0, "", invalid("The recipient is offline and offline delivery is off.")
	}
	if guest {
		return recipient, "2 minutes", nil
	}
	return recipient, "24 hours", nil
}

func (q *request) react() (any, error) {
	var input struct {
		Emoji string
		Add   bool
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	switch input.Emoji {
	case "like", "love", "laugh", "party":
	default:
		return nil, invalid("Unknown reaction.")
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var channel int64
	err = tx.QueryRowContext(q, `SELECT m.channel_id FROM messages m JOIN access a USING(channel_id)
		WHERE m.id=?1 AND a.user_id=?2 AND a.can_send AND (m.queued_until IS NULL OR m.queued_until>datetime('now','subsec'))`, q.id(), q.user).Scan(&channel)
	if err != nil {
		return nil, err
	}
	query := `DELETE FROM reactions WHERE message_id=?1 AND user_id=?2 AND emoji=?3`
	if input.Add {
		query = `INSERT INTO reactions VALUES(?1,?2,?3) ON CONFLICT DO NOTHING`
	}
	if _, err = tx.ExecContext(q, query, q.id(), q.user, input.Emoji); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyChannel(channel, 0)
	return true, nil
}

func (q *request) edit() (any, error) {
	body, _, err := q.message()
	if err != nil {
		return nil, err
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var channel int64
	err = tx.QueryRowContext(q, `SELECT m.channel_id FROM messages m JOIN access a ON a.channel_id=m.channel_id
		WHERE m.user_id=?1 AND m.id=?2 AND a.user_id=?1 AND a.can_send
		AND (m.queued_until IS NULL OR m.queued_until>datetime('now','subsec'))`, q.user, q.id()).Scan(&channel)
	if err != nil {
		return nil, err
	}
	mentioned, err := q.mentions(tx, channel, body)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, `UPDATE messages SET body=?1,edited=true,mentions=?2 WHERE id=?3`,
		body, mentioned, q.id()); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyChannel(channel, 0)
	return true, nil
}

// Owners and moderators pin in channels; anyone who can send pins in a
// direct message or private group, as in Stoat.
func (q *request) pin() (any, error) {
	var input struct{ Pinned bool }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	var channel int64
	err := q.db.QueryRowContext(q, `UPDATE messages SET pinned=?1 WHERE id=?2
		AND (queued_until IS NULL OR queued_until>datetime('now','subsec'))
		AND EXISTS(SELECT 1 FROM access a JOIN channels c ON c.id=a.channel_id
			WHERE a.channel_id=messages.channel_id AND a.user_id=?3 AND a.can_send
			AND (a.role IN ('moderator','owner') OR c.direct_key IS NOT NULL OR c.private_group))
		RETURNING channel_id`, input.Pinned, q.id(), q.user).Scan(&channel)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(channel, 0)
	return true, nil
}

func (q *request) remove() (any, error) {
	var channel int64
	err := q.db.QueryRowContext(q, `DELETE FROM messages WHERE id=?2 AND EXISTS(
		SELECT 1 FROM access a WHERE a.channel_id=messages.channel_id AND a.user_id=?1 AND a.can_send
		AND (messages.user_id=?1 OR a.role IN ('moderator','owner'))) RETURNING channel_id`, q.user, q.id()).Scan(&channel)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(channel, 0)
	return true, nil
}

func (q *request) read() (any, error) {
	var input struct{ Last int }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	err := requireChange(q.db.ExecContext(q, `INSERT INTO reads SELECT a.channel_id,a.user_id,m.id FROM access a
		JOIN messages m USING(channel_id) WHERE a.channel_id=?1 AND a.user_id=?2 AND m.id=?3
		ON CONFLICT(channel_id,user_id) DO UPDATE SET last_id=max(reads.last_id,excluded.last_id)`, q.id(), q.user, input.Last))
	if err != nil {
		return nil, err
	}
	return true, nil
}
