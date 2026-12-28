package main

import (
	"strings"
	"unicode/utf8"
)

func (q *request) message() (string, error) {
	var input struct{ Body string }
	if err := q.decode(&input); err != nil {
		return "", err
	}
	body := strings.TrimSpace(input.Body)
	if body == "" || utf8.RuneCountInString(body) > 4000 {
		return "", invalid("Send a message of 1-4000 characters.")
	}
	return body, nil
}

func (q *request) send() (any, error) {
	body, err := q.message()
	if err != nil {
		return nil, err
	}
	var id int
	err = q.db.QueryRow(q, `INSERT INTO messages(channel_id,user_id,body)
		SELECT channel_id,user_id,$1 FROM access WHERE user_id=$2 AND channel_id=$3 RETURNING id`, body, q.user, q.id()).Scan(&id)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(q.id(), q.user)
	return id, nil
}

func (q *request) edit() (any, error) {
	body, err := q.message()
	if err != nil {
		return nil, err
	}
	var channel int
	err = q.db.QueryRow(q, `UPDATE messages m SET body=$1,edited=true FROM access a
		WHERE m.channel_id=a.channel_id AND a.user_id=$2 AND m.user_id=$2 AND m.id=$3 RETURNING m.channel_id`, body, q.user, q.id()).Scan(&channel)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(channel, 0)
	return true, nil
}

func (q *request) remove() (any, error) {
	var channel int
	err := q.db.QueryRow(q, `DELETE FROM messages m USING access a WHERE m.channel_id=a.channel_id
		AND a.user_id=$1 AND m.id=$2 AND (m.user_id=$1 OR a.role IN ('moderator','owner')) RETURNING m.channel_id`, q.user, q.id()).Scan(&channel)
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
	result, err := q.db.Exec(q, `INSERT INTO reads SELECT a.channel_id,a.user_id,m.id FROM access a
		JOIN messages m USING(channel_id) WHERE a.channel_id=$1 AND a.user_id=$2 AND m.id=$3
		ON CONFLICT(channel_id,user_id) DO UPDATE SET last_id=greatest(reads.last_id,excluded.last_id)`, q.id(), q.user, input.Last)
	if err != nil {
		return nil, err
	}
	if result.RowsAffected() == 0 {
		return nil, forbidden
	}
	return true, nil
}
