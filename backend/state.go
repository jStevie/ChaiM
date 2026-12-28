package main

import (
	"strconv"
	"time"
)

type snapshot struct {
	Key         string           `json:"identity"`
	Flags       features         `json:"flags"`
	Version     string           `json:"version"`
	Sections    []string         `json:"sections"`
	Admin       bool             `json:"admin"`
	Communities []map[string]any `json:"communities"`
	Bans        []map[string]any `json:"bans"`
	Friends     []map[string]any `json:"friends"`
	Me          map[string]any   `json:"me"`
	Channels    []map[string]any `json:"channels"`
	Directory   []map[string]any `json:"directory"`
	Active      int64            `json:"active"`
	Members     []map[string]any `json:"members"`
	Messages    []map[string]any `json:"messages"`
}

func (q *request) state() (any, error) {
	s := snapshot{Key: q.key, Flags: q.flags, Version: q.version, Sections: append([]string{}, q.sections()...), Admin: q.control.admin(q.key)}
	me, err := q.list(`SELECT u.id,u.username,u.display,u.bio,u.primary_nickname,
		(u.password IS NOT NULL) AS identified,u.enforce_identification,
		EXISTS(SELECT 1 FROM sessions WHERE user_id=u.id AND digest=?2 AND guest) AS guest,
		u.staff FROM users u WHERE u.id=?1`, q.user, q.session)
	if err != nil {
		return nil, err
	}
	if len(me) == 0 {
		return nil, signedOut
	}
	s.Me = me[0]
	s.Me["staff"] = q.staff
	if err = q.communityState(&s); err != nil {
		return nil, err
	}
	if s.Friends, err = q.friendshipState(); err != nil {
		return nil, err
	}
	if _, err = q.db.ExecContext(q, `UPDATE messages SET queued_until=NULL WHERE recipient_id=?1
		AND queued_until>datetime('now','subsec') AND EXISTS(SELECT 1 FROM access a
			WHERE a.user_id=?1 AND a.channel_id=messages.channel_id)`, q.user); err != nil {
		return nil, err
	}
	s.Channels, err = q.list(`SELECT c.id,coalesce((SELECT CASE WHEN ?2 THEN u.display ELSE u.username END
			FROM channel_members x JOIN users u ON x.user_id=u.id WHERE x.channel_id=c.id
			AND c.direct_key IS NOT NULL AND x.user_id<>?1 LIMIT 1),c.name) AS name,
		c.direct_key IS NOT NULL AS direct,c.private_group,c.community_id,c.conversation_key,
		c.registered,c.keep_history,c.listed,c.created_by,
		coalesce(m.role,'member') AS role,m.can_send,
		(SELECT count(*) FROM messages msg WHERE msg.channel_id=c.id AND msg.user_id IS DISTINCT FROM ?1
			AND (msg.queued_until IS NULL OR msg.queued_until>datetime('now','subsec'))
			AND msg.id>coalesce(r.last_id,0)) AS unread
		FROM access m JOIN channels c ON c.id=m.channel_id
		LEFT JOIN reads r ON r.channel_id=c.id AND r.user_id=m.user_id
		WHERE m.user_id=?1 ORDER BY c.id`, q.user, q.flags["displayNames"])
	if err != nil {
		return nil, err
	}
	s.Directory, err = q.publicDirectory()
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
		id := channel["id"].(int64)
		if s.Active == 0 || strconv.FormatInt(id, 10) == target {
			s.Active = id
		}
	}
	s.Members, err = q.list(`SELECT u.id,u.username,u.display,u.bio,a.role,
		(u.password IS NOT NULL) AS identified,u.primary_nickname,u.enforce_identification
		FROM users u JOIN access a ON a.user_id=u.id
		WHERE a.channel_id=?1 ORDER BY u.username`, s.Active)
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
	for _, member := range s.Members {
		member["online"] = present[strconv.FormatInt(member["id"].(int64), 10)]
	}
	count, err := strconv.Atoi(q.r.URL.Query().Get("limit"))
	if err != nil || count < 1 || count > 500 {
		count = 60
	}
	s.Messages, err = q.recentMessages(s.Active, count)
	return s, err
}

func (q *request) loadMessages(channel int64, count int) ([]map[string]any, error) {
	created := `strftime('%Y-%m-%dT%H:%M:%fZ',m.created)`
	reactions := `(SELECT json_group_array(json_object('emoji',emoji,'count',total,
			'mine',json(CASE WHEN mine THEN 'true' ELSE 'false' END))) FROM (
			SELECT emoji,count(*) AS total,max(user_id=?1) AS mine
			FROM reactions WHERE message_id=m.id GROUP BY emoji ORDER BY emoji
		) t)`
	if q.db.pg {
		created = `to_char(m.created AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS.MS"Z"')`
		reactions = `(SELECT coalesce(json_agg(json_build_object('emoji',emoji,'count',total,'mine',mine)
			ORDER BY emoji)::text,'[]') FROM (SELECT emoji,count(*) AS total,bool_or(user_id=?1) AS mine
			FROM reactions WHERE message_id=m.id GROUP BY emoji) t)`
	}
	if !q.flags["reactions"] {
		reactions = `'[]'`
	}
	return q.list(`SELECT * FROM (
		SELECT m.id,m.user_id AS author,CASE WHEN ?4 THEN coalesce(u.display,m.author_nick) ELSE m.author_nick END AS display,m.body,
		`+created+` AS created,m.edited,f.filename,f.mime,`+reactions+` AS reactions
		FROM messages m JOIN access a ON a.channel_id=m.channel_id
		LEFT JOIN users u ON u.id=m.user_id
		LEFT JOIN attachments f ON f.message_id=m.id
		WHERE a.user_id=?1 AND m.channel_id=?2 AND
			(m.queued_until IS NULL OR m.queued_until>datetime('now','subsec'))
		ORDER BY m.id DESC LIMIT ?3
	) recent ORDER BY id`, q.user, channel, count, q.flags["displayNames"])
}
