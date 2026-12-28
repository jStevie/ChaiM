package main

import (
	"strconv"
	"time"
)

type snapshot struct {
	Me       map[string]any   `json:"me"`
	Spaces   []map[string]any `json:"spaces"`
	Channels []map[string]any `json:"channels"`
	Active   int              `json:"active"`
	Members  []map[string]any `json:"members"`
	Messages []map[string]any `json:"messages"`
	Friends  []map[string]any `json:"friends"`
}

func (q *request) state() (any, error) {
	var s snapshot
	me, err := q.list("SELECT id,username,display,bio FROM users WHERE id=$1", q.user)
	if err != nil {
		return nil, err
	}
	s.Me = me[0]
	s.Friends, err = q.list(`SELECT u.id,u.display,u.username,u.bio,
		CASE WHEN f.accepted THEN 'friend' WHEN f.sender=$1 THEN 'sent' ELSE 'received' END AS status
		FROM friendships f JOIN users u ON u.id IN (f.sender,f.recipient)
		WHERE $1 IN (f.sender,f.recipient) AND u.id<>$1 ORDER BY u.display`, q.user)
	if err != nil {
		return nil, err
	}
	s.Spaces, err = q.list(`SELECT s.id,s.name,m.role,
		CASE WHEN m.role IN ('owner','moderator') THEN s.invite::text ELSE '' END invite,
		CASE WHEN m.role='owner' THEN (
			SELECT coalesce(json_agg(json_build_object('id',u.id,'username',u.username)),'[]')
			FROM memberships b JOIN users u ON u.id=b.user_id WHERE b.space_id=s.id AND b.role='banned'
		) ELSE '[]' END AS banned
		FROM spaces s JOIN memberships m ON m.space_id=s.id
		WHERE m.user_id=$1 AND m.role<>'banned' ORDER BY s.id`, q.user)
	if err != nil {
		return nil, err
	}
	s.Channels, err = q.list(`SELECT c.id,c.space_id AS space,
		CASE WHEN c.direct_key IS NULL THEN c.name ELSE (
			SELECT u.display FROM participants p JOIN users u ON p.user_id=u.id
			WHERE p.channel_id=c.id AND p.user_id<>a.user_id
		) END AS name,
		(SELECT count(*) FROM messages m WHERE m.channel_id=c.id AND m.user_id<>a.user_id
		AND m.id>coalesce(r.last_id,0)) AS unread
		FROM access a JOIN channels c ON c.id=a.channel_id LEFT JOIN reads r USING(channel_id,user_id)
		WHERE a.user_id=$1 ORDER BY c.id`, q.user)
	if err != nil {
		return nil, err
	}
	s.Members = []map[string]any{}
	s.Messages = []map[string]any{}
	if len(s.Channels) == 0 {
		return s, nil
	}
	target := q.r.URL.Query().Get("channel")
	for _, channel := range s.Channels {
		id := int(channel["id"].(int32))
		if s.Active == 0 || strconv.Itoa(id) == target {
			s.Active = id
		}
	}
	s.Members, err = q.list(`SELECT u.id,u.username,u.display,u.bio,a.role FROM users u
		JOIN access a ON a.user_id=u.id WHERE a.channel_id=$1 AND EXISTS
		(SELECT FROM access WHERE channel_id=$1 AND user_id=$2) ORDER BY u.display`, s.Active, q.user)
	if err != nil {
		return nil, err
	}
	online, err := q.cache.ZRangeByScore(q, "online", onlineRange(time.Now())).Result()
	if err != nil {
		return nil, err
	}
	present := make(map[string]bool, len(online))
	for _, id := range online {
		present[id] = true
	}
	for _, m := range s.Members {
		m["online"] = present[strconv.Itoa(int(m["id"].(int32)))]
	}
	count, err := strconv.Atoi(q.r.URL.Query().Get("limit"))
	if err != nil || count < 1 || count > 500 {
		count = 60
	}
	s.Messages, err = q.list(`SELECT * FROM (
		SELECT m.id,m.user_id AS author,u.display,m.body,m.created,m.edited,f.filename,f.mime,
		(SELECT coalesce(json_agg(t),'[]') FROM (
			SELECT emoji,count(*) AS count,bool_or(user_id=$1) AS mine
			FROM reactions WHERE message_id=m.id GROUP BY emoji ORDER BY emoji
		) t) AS reactions
		FROM messages m JOIN users u ON u.id=m.user_id JOIN access a ON a.channel_id=m.channel_id
		LEFT JOIN attachments f ON f.message_id=m.id
		WHERE a.user_id=$1 AND m.channel_id=$2 ORDER BY m.id DESC LIMIT $3
	) recent ORDER BY id`, q.user, s.Active, count)
	return s, err
}
