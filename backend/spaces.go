package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

var channelName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

func cleanChannelName(value string) (string, error) {
	value = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(value), "#"))
	if !channelName.MatchString(value) {
		return "", invalid("Use a channel name of 1-40 letters, digits, underscores or hyphens.")
	}
	return value, nil
}

func (q *request) joinChannel() (any, error) {
	var input struct{ Name string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	name, err := cleanChannelName(input.Name)
	if err != nil {
		return nil, err
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(q, `SELECT id FROM channels WHERE lower(name)=?1 AND direct_key IS NULL AND community_id IS NULL AND NOT private_group`, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		if !q.flags["joinCreate"] || q.guestSession && !q.flags["guestCreate"] {
			return nil, invalid("Join an existing channel. Channel creation is not available to you.")
		}
		err = tx.QueryRowContext(q, `INSERT INTO channels(name,created_by,conversation_key) VALUES(?1,?2,?3) RETURNING id`, name, q.user, rand.Text()).Scan(&id)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, `INSERT INTO channel_members(channel_id,user_id)
		VALUES(?1,?2) ON CONFLICT DO NOTHING`, id, q.user); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, `UPDATE channel_members SET role='owner' WHERE channel_id=?1 AND user_id=?2
		AND NOT EXISTS(SELECT 1 FROM channel_members WHERE channel_id=?1 AND role='owner')
		AND NOT EXISTS(SELECT 1 FROM channels WHERE id=?1 AND registered)`, id, q.user); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyChannel(id, 0)
	return id, nil
}

func (q *request) partChannel() (any, error) {
	var input struct {
		Channel int64
		Name    string
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	id := input.Channel
	if input.Name != "" {
		name, err := cleanChannelName(input.Name)
		if err != nil {
			return nil, err
		}
		if err = q.db.QueryRowContext(q, "SELECT id FROM channels WHERE lower(name)=?1 AND direct_key IS NULL AND community_id IS NULL AND NOT private_group", name).Scan(&id); err != nil {
			return nil, err
		}
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var role string
	var registered, keep bool
	err = tx.QueryRowContext(q, `SELECT CASE WHEN c.registered AND c.created_by=m.user_id
		THEN 'owner' ELSE m.role END,c.registered,c.keep_history
		FROM channel_members m JOIN channels c ON c.id=m.channel_id
		WHERE m.channel_id=?1 AND m.user_id=?2 AND c.direct_key IS NULL AND c.community_id IS NULL AND NOT c.private_group`,
		id, q.user).Scan(&role, &registered, &keep)
	if err != nil {
		return nil, err
	}
	if err = q.endChannelCall(q, q.user, id); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, "DELETE FROM channel_members WHERE channel_id=?1 AND user_id=?2", id, q.user); err != nil {
		return nil, err
	}
	var members int
	if err = tx.QueryRowContext(q, "SELECT count(*) FROM channel_members WHERE channel_id=?1", id).Scan(&members); err != nil {
		return nil, err
	}
	if members == 0 {
		if !registered {
			if _, err = tx.ExecContext(q, "DELETE FROM channels WHERE id=?1", id); err != nil {
				return nil, err
			}
		} else if !keep {
			if _, err = tx.ExecContext(q, "DELETE FROM messages WHERE channel_id=?1", id); err != nil {
				return nil, err
			}
		}
	} else if !registered && role == "owner" {
		if _, err = tx.ExecContext(q, `UPDATE channel_members SET role='owner'
			WHERE channel_id=?1 AND user_id=(SELECT user_id FROM channel_members
			WHERE channel_id=?1 ORDER BY joined,user_id LIMIT 1)`, id); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyChannel(id, 0)
	return true, nil
}

func (q *request) registerChannel() (any, error) {
	err := requireChange(q.db.ExecContext(q, `UPDATE channels AS c SET registered=true,created_by=?2
		FROM channel_members m JOIN users u ON u.id=m.user_id
		WHERE c.id=?1 AND m.channel_id=c.id AND m.user_id=?2 AND m.role='owner'
		AND c.community_id IS NULL AND NOT c.private_group AND c.direct_key IS NULL
		AND u.password IS NOT NULL AND NOT c.registered`, q.id(), q.user))
	if err != nil {
		return nil, err
	}
	q.notifyChannel(q.id(), 0)
	return true, nil
}

func (q *request) channelSettings() (any, error) {
	var input struct {
		KeepHistory *bool
		Listed      *bool
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if (input.KeepHistory == nil) == (input.Listed == nil) {
		return nil, invalid("Choose one channel setting to change.")
	}
	if input.KeepHistory != nil && !q.flags["history"] || input.Listed != nil && (!q.flags["listings"] || !q.staff) {
		return nil, forbidden
	}
	if input.KeepHistory != nil {
		err := requireChange(q.db.ExecContext(q, `UPDATE channels AS c SET keep_history=?1 FROM access m
			WHERE c.id=?2 AND c.registered AND m.channel_id=c.id AND m.user_id=?3 AND m.role='owner'
			AND c.created_by=?3 AND c.community_id IS NULL AND NOT c.private_group AND c.direct_key IS NULL`, *input.KeepHistory, q.id(), q.user))
		if err != nil {
			return nil, err
		}
	}
	if input.Listed != nil {
		err := requireChange(q.db.ExecContext(q, `UPDATE channels SET listed=?1 WHERE id=?2 AND registered
			AND community_id IS NULL AND direct_key IS NULL AND NOT private_group`, *input.Listed, q.id()))
		if err != nil {
			return nil, err
		}
	}
	q.notifyChannel(q.id(), 0)
	return true, nil
}

func (q *request) channelRole() (any, error) {
	var input struct {
		User int64
		Role string
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if input.Role != "member" && input.Role != "moderator" {
		return nil, invalid("Channel roles can be member or moderator.")
	}
	err := requireChange(q.db.ExecContext(q, `UPDATE channel_members AS target SET role=?1
		FROM access actor,channels c
		WHERE target.channel_id=?2 AND actor.channel_id=?2 AND actor.user_id=?3 AND target.user_id=?4
		AND c.id=?2 AND (actor.role='owner' OR ?5)
		AND c.direct_key IS NULL AND c.community_id IS NULL AND NOT c.private_group
		AND (?6 OR EXISTS(SELECT 1 FROM users WHERE id=?4 AND password IS NOT NULL))
		AND target.role<>'owner' AND target.user_id<>?3`, input.Role, q.id(), q.user, input.User, q.staff, q.flags["guestModeration"] || input.Role == "member"))
	if err != nil {
		return nil, err
	}
	q.notifyChannel(q.id(), 0)
	return true, nil
}

func (q *request) directory() (any, error) {
	return q.publicDirectory()
}

func (q *request) openPrivate() (any, error) {
	var input struct{ Nickname, Account string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	registered := input.Account != ""
	if registered {
		if q.guestSession {
			return nil, forbidden
		}
		input.Nickname = input.Account
	} else if !q.flags["nicknameDMs"] {
		return nil, forbidden
	}
	nick, err := validateNick(input.Nickname)
	if err != nil {
		return nil, err
	}
	channel, err := q.privateChannel(nick, registered)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(channel, 0)
	return channel, nil
}

// A move can reuse an expired guest's numeric ID. Only the two actual
// memberships identify an existing conversation, including older IRC pairs.
func (q *request) existingPrivate(db rowQuery, other int64) (int64, error) {
	var id int64
	err := db.QueryRowContext(q, `SELECT c.id FROM channels c
		JOIN channel_members a ON a.channel_id=c.id AND a.user_id=?1
		JOIN channel_members b ON b.channel_id=c.id AND b.user_id=?2
		WHERE c.direct_key IS NOT NULL`, q.user, other).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func (q *request) privateChannel(nick string, registered bool) (int64, error) {
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var recipient int64
	var key string
	err = tx.QueryRowContext(q, `SELECT u.id,u.account_key FROM (
		SELECT user_id,0 AS priority FROM nickname_claims WHERE NOT ?2 AND nickname=?1 AND expires>datetime('now','subsec')
		UNION ALL SELECT user_id,1 FROM registered_nicknames WHERE nickname=?1
	) candidates JOIN users u ON u.id=candidates.user_id ORDER BY priority LIMIT 1`, nick, registered).Scan(&recipient, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, invalid("That nickname is not available for private messages.")
	}
	if err != nil {
		return 0, err
	}
	if recipient == q.user {
		return 0, invalid("You can't message yourself.")
	}
	if err = q.allowDM(tx, recipient); err != nil {
		return 0, err
	}
	channel, err := q.existingPrivate(tx, recipient)
	if err != nil || channel != 0 {
		return channel, err
	}
	pair := min(key, q.key) + ":" + max(key, q.key)
	err = tx.QueryRowContext(q, `INSERT INTO channels(name,direct_key,conversation_key)
		VALUES(?1,?2,?3) RETURNING id`, nick, pair, rand.Text()).Scan(&channel)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(q, `INSERT INTO channel_members(channel_id,user_id) VALUES(?1,?2),(?1,?3)`, channel, q.user, recipient)
	if err != nil {
		return 0, err
	}
	return channel, tx.Commit()
}

func (q *request) allowDM(db rowQuery, recipient int64) error {
	var guest bool
	var key string
	if err := db.QueryRowContext(q, `SELECT password IS NULL,account_key FROM users WHERE id=?1`, recipient).Scan(&guest, &key); err != nil {
		return err
	}
	if !q.flags["direct"] || q.control.Disabled[key] || (guest || q.guestSession) && (!q.flags["guestDMs"] || !q.flags["guests"]) {
		return forbidden
	}
	if q.flags["dmFriends"] {
		return q.checkFriend(db, recipient)
	}
	return nil
}

func (q *request) privateMessage() (any, error) {
	var input struct{ Nickname, Body string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	nick, err := validateNick(input.Nickname)
	if err != nil {
		return nil, err
	}
	body := strings.TrimSpace(input.Body)
	if body == "" || utf8.RuneCountInString(body) > 4000 {
		return nil, invalid("Send a private message of 1-4000 characters.")
	}
	channel, err := q.privateChannel(nick, false)
	if err != nil {
		return nil, err
	}
	id, err := q.post(channel, body, nil, 0)
	if err != nil {
		return nil, err
	}
	return map[string]int64{"channel": channel, "message": id}, nil
}
