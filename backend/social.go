package main

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

func (q *request) notes() (any, error) {
	if q.guestSession {
		return nil, forbidden
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(q, `SELECT c.id FROM channels c
		WHERE c.private_group AND c.created_by=?1 AND c.name='Saved Notes'
		AND EXISTS(SELECT 1 FROM channel_members WHERE channel_id=c.id AND user_id=?1)
		AND (SELECT count(*) FROM channel_members WHERE channel_id=c.id)=1 LIMIT 1`, q.user).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(q, `INSERT INTO channels(name,created_by,private_group,keep_history,conversation_key)
			VALUES('Saved Notes',?1,true,true,?2) RETURNING id`, q.user, rand.Text()).Scan(&id)
		if err == nil {
			_, err = tx.ExecContext(q, "INSERT INTO channel_members(channel_id,user_id) VALUES(?1,?2)", id, q.user)
		}
	}
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyUser(q.user)
	return id, nil
}

func (q *request) friend() (any, error) {
	var input struct{ Nickname, Action string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if input.Action != "remove" && !q.flags["requests"] {
		return nil, forbidden
	}
	key, other, err := registeredAccount(q, q.db, input.Nickname)
	if err != nil {
		return nil, err
	}
	if other == q.user || q.control.Disabled[key] && input.Action != "remove" {
		return nil, invalid("Choose another active registered account.")
	}
	var query string
	switch input.Action {
	case "request":
		query = "INSERT INTO friendships(requester,recipient) VALUES(?1,?2)"
	case "accept":
		query = "UPDATE friendships SET accepted=true WHERE requester=?2 AND recipient=?1 AND NOT accepted"
	case "remove":
		if q.flags["dmFriends"] && q.media != nil {
			channel, err := q.existingPrivate(q.db, other)
			if err != nil {
				return nil, err
			}
			if channel != 0 {
				if err = q.media.rpc(q, "DeleteRoom", fmt.Sprintf("channel-%d", channel), map[string]any{}, nil); err != nil {
					return nil, err
				}
			}
		}
		query = "DELETE FROM friendships WHERE (requester=?1 AND recipient=?2) OR (requester=?2 AND recipient=?1)"
	default:
		return nil, invalid("Choose request, accept or remove.")
	}
	if err = requireChange(q.db.ExecContext(q, query, q.user, other)); err != nil {
		return nil, err
	}
	q.notifyUser(other)
	q.notifyUser(q.user)
	return true, nil
}

func (q *request) checkFriend(db rowQuery, id int64) error {
	if !q.flags["friends"] {
		return invalid("Friends is off. The friends-only restriction still applies.")
	}
	var ok bool
	err := db.QueryRowContext(q, `SELECT EXISTS(SELECT 1 FROM friendships WHERE accepted AND
		((requester=?1 AND recipient=?2) OR (requester=?2 AND recipient=?1)))`, q.user, id).Scan(&ok)
	if err != nil {
		return err
	}
	if !ok {
		return invalid("Only accepted friends can be invited or messaged here.")
	}
	return nil
}

func (q *request) group() (any, error) {
	var input struct {
		Name    string
		Members []string
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 50 || len(input.Members) < 2 || len(input.Members) > 9 {
		return nil, invalid("Choose a group name of 1-50 characters and 2-9 other registered accounts.")
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	members := map[int64]bool{q.user: true}
	for _, nick := range input.Members {
		key, id, err := registeredAccount(q, tx, nick)
		if err != nil {
			return nil, err
		}
		if members[id] || q.control.Disabled[key] {
			return nil, invalid("Choose distinct, enabled accounts other than your own.")
		}
		if q.flags["groupFriends"] {
			if err = q.checkFriend(tx, id); err != nil {
				return nil, err
			}
		}
		members[id] = true
	}
	var id int64
	err = tx.QueryRowContext(q, `INSERT INTO channels(name,created_by,private_group,keep_history,conversation_key)
		VALUES(?1,?2,true,true,?3) RETURNING id`, name, q.user, rand.Text()).Scan(&id)
	if err != nil {
		return nil, err
	}
	for user := range members {
		if _, err = tx.ExecContext(q, "INSERT INTO channel_members(channel_id,user_id) VALUES(?1,?2)", id, user); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyChannel(id, 0)
	return id, nil
}

func (q *request) friendshipState() ([]map[string]any, error) {
	if !q.flags["friends"] || q.guestSession {
		return []map[string]any{}, nil
	}
	return q.list(`SELECT u.id,u.primary_nickname AS name,u.display,f.accepted,f.requester=?1 AS outgoing
		FROM friendships f JOIN users u ON u.id=CASE WHEN requester=?1 THEN recipient ELSE requester END
		WHERE requester=?1 OR recipient=?1 ORDER BY u.primary_nickname`, q.user)
}
