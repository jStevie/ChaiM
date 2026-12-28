package main

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func (q *request) friend() (any, error) {
	var input struct{ Username, Action string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	var other int
	err := q.db.QueryRow(q, `SELECT id FROM users WHERE username=$1 AND id<>$2`,
		strings.ToLower(strings.TrimSpace(input.Username)), q.user).Scan(&other)
	if err != nil {
		return nil, err
	}
	var query string
	switch input.Action {
	case "request":
		query = `INSERT INTO friendships(sender,recipient) VALUES($1,$2)`
	case "accept":
		query = `UPDATE friendships SET accepted=true WHERE sender=$2 AND recipient=$1 AND NOT accepted`
	case "remove":
		query = `DELETE FROM friendships WHERE (sender=$1 AND recipient=$2) OR (sender=$2 AND recipient=$1)`
	default:
		return nil, invalid("Unknown friend action.")
	}
	tag, err := q.db.Exec(q, query, q.user, other)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, invalid("That friend request is no longer available.")
	}
	q.notify(0, 0, "SELECT $1::integer", other)
	return true, nil
}

func (q *request) conversation() (any, error) {
	var input struct {
		Name  string
		Users []int
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if len(input.Users) < 1 || len(input.Users) > 9 {
		return nil, invalid("Choose 1-9 friends.")
	}
	var key *string
	name := strings.TrimSpace(input.Name)
	if len(input.Users) == 1 {
		other := input.Users[0]
		pair := fmt.Sprintf("%d:%d", min(other, q.user), max(other, q.user))
		key = &pair
		name = ""
	} else if name == "" || utf8.RuneCountInString(name) > 40 {
		return nil, invalid("Name the group in 1-40 characters.")
	}
	tx, err := q.db.Begin(q)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(q)
	var count int
	err = tx.QueryRow(q, `SELECT count(*) FROM friendships WHERE accepted AND
		((sender=$1 AND recipient=ANY($2::int[])) OR (recipient=$1 AND sender=ANY($2::int[])))`, q.user, input.Users).Scan(&count)
	if err != nil {
		return nil, err
	}
	if count != len(input.Users) {
		return nil, invalid("Select distinct friends who accepted your request.")
	}
	var id int
	err = tx.QueryRow(q, `INSERT INTO channels(name,direct_key) VALUES($1,$2)
		ON CONFLICT(direct_key) DO UPDATE SET name=excluded.name RETURNING id`, name, key).Scan(&id)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(q, `INSERT INTO participants SELECT $1,unnest($2::int[]) ON CONFLICT DO NOTHING`, id, append(input.Users, q.user))
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(q); err != nil {
		return nil, err
	}
	q.notifyChannel(id, 0)
	return id, nil
}
