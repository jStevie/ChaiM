package main

import (
	"strings"
	"unicode/utf8"
)

func (q *request) name() (string, error) {
	var input struct{ Name string }
	if err := q.decode(&input); err != nil {
		return "", err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 40 {
		return "", invalid("Names must be 1-40 characters.")
	}
	return name, nil
}

func (q *request) rotateInvite() (any, error) {
	result, err := q.db.Exec(q, `UPDATE spaces s SET invite=gen_random_uuid()
		FROM memberships m WHERE m.space_id=s.id AND s.id=$1 AND s.id<>1
		AND m.user_id=$2 AND m.role='owner'`, q.id(), q.user)
	if err != nil {
		return nil, err
	}
	if result.RowsAffected() == 0 {
		return nil, forbidden
	}
	q.notifySpace(q.id())
	return true, nil
}

func (q *request) createSpace() (any, error) {
	name, err := q.name()
	if err != nil {
		return nil, err
	}
	var id int
	err = q.db.QueryRow(q, `WITH created AS (INSERT INTO spaces(name) VALUES($1) RETURNING id),
		owner AS (INSERT INTO memberships SELECT id,$2,'owner' FROM created)
		INSERT INTO channels(space_id,name) SELECT id,'general' FROM created RETURNING id`, name, q.user).Scan(&id)
	return id, err
}

func (q *request) join() (any, error) {
	var input struct{ Invite string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	var space, id int
	err := q.db.QueryRow(q, `WITH joined AS (
		INSERT INTO memberships SELECT id,$1,'member' FROM spaces WHERE invite::text=$2
		ON CONFLICT DO NOTHING RETURNING space_id
	) SELECT space_id,id FROM channels JOIN joined USING(space_id) ORDER BY id LIMIT 1`, q.user, strings.TrimSpace(input.Invite)).Scan(&space, &id)
	if err != nil {
		return nil, err
	}
	q.notifySpace(space)
	return id, nil
}

func (q *request) createChannel() (any, error) {
	name, err := q.name()
	if err != nil {
		return nil, err
	}
	var id int
	err = q.db.QueryRow(q, `INSERT INTO channels(space_id,name)
		SELECT space_id,$1 FROM memberships WHERE space_id=$2 AND user_id=$3 AND role IN ('owner','moderator')
		RETURNING id`, name, q.id(), q.user).Scan(&id)
	if err != nil {
		return nil, err
	}
	q.notifySpace(q.id())
	return id, nil
}

func (q *request) role() (any, error) {
	var input struct {
		User int
		Role string
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	switch input.Role {
	case "member", "moderator", "banned":
	default:
		return nil, invalid("Unknown role.")
	}
	result, err := q.db.Exec(q, `UPDATE memberships target SET role=$1 FROM memberships actor
		WHERE actor.space_id=$2 AND target.space_id=$2 AND actor.user_id=$3 AND target.user_id=$4
		AND target.user_id<>actor.user_id AND target.role<>'owner'
		AND (actor.role='owner' OR (actor.role='moderator' AND target.role='member' AND $1='banned'))`,
		input.Role, q.id(), q.user, input.User)
	if err != nil {
		return nil, err
	}
	if result.RowsAffected() == 0 {
		return nil, forbidden
	}
	q.notifySpace(q.id())
	return true, nil
}
