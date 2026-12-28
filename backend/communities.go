package main

import (
	"context"
	"crypto/rand"
	"strings"
	"unicode/utf8"
)

func autoEnroll(f features) bool {
	return f["communities"] && f["commons"] && f["autoJoin"]
}

func enroll(ctx context.Context, tx *transaction, user int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO community_members(community_id,user_id,role)
		SELECT c.id,u.id,'member' FROM communities c CROSS JOIN users u
		WHERE c.commons AND u.password IS NOT NULL AND (?1=0 OR u.id=?1)
		ON CONFLICT DO NOTHING`, user)
	return err
}

func (q *request) createCommunity(tx *transaction, name string, commons bool) (int64, error) {
	var id int64
	err := tx.QueryRowContext(q, `INSERT INTO communities(name,invite,commons) VALUES(?1,?2,?3) RETURNING id`,
		name, rand.Text(), commons).Scan(&id)
	if err != nil {
		return 0, err
	}
	if _, err = tx.ExecContext(q, "INSERT INTO community_members VALUES(?1,?2,'owner')", id, q.user); err != nil {
		return 0, err
	}
	names := []string{"general"}
	if commons {
		names = append(names, "introductions", "ideas")
	}
	var first int64
	for _, channel := range names {
		var created int64
		err = tx.QueryRowContext(q, `INSERT INTO channels(name,created_by,community_id,registered,keep_history,conversation_key)
			VALUES(?1,?2,?3,true,true,?4) RETURNING id`, channel, q.user, id, rand.Text()).Scan(&created)
		if err != nil {
			return 0, err
		}
		if first == 0 {
			first = created
		}
	}
	return first, nil
}

func (q *request) newCommunity() (any, error) {
	var input struct{ Name string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 50 || strings.EqualFold(name, "ChaiM Commons") {
		return nil, invalid("Choose a Community name of 1-50 characters other than ChaiM Commons.")
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	first, err := q.createCommunity(tx, name, false)
	if err != nil {
		return nil, err
	}
	return first, tx.Commit()
}

func (q *request) joinCommunity() (any, error) {
	var input struct{ Invite string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	var id, first int64
	err := q.db.QueryRowContext(q, `SELECT b.id,min(c.id) FROM communities b JOIN channels c ON c.community_id=b.id
		WHERE b.invite=?1 AND (NOT b.commons OR ?2) GROUP BY b.id`, strings.TrimSpace(input.Invite), q.flags["commons"]).Scan(&id, &first)
	if err != nil {
		return nil, err
	}
	if err = requireChange(q.db.ExecContext(q, `INSERT INTO community_members VALUES(?1,?2,'member')
		ON CONFLICT(community_id,user_id) DO UPDATE SET role=community_members.role WHERE community_members.role<>'banned'`, id, q.user)); err != nil {
		return nil, err
	}
	q.notifyChannel(first, 0)
	return first, nil
}

func (q *request) joinDiscoveredCommunity() (any, error) {
	var id, first int64
	err := q.db.QueryRowContext(q, `SELECT c.id,min(ch.id) FROM communities c
		JOIN channels ch ON ch.community_id=c.id
		LEFT JOIN community_members existing ON existing.community_id=c.id AND existing.user_id=?2
		WHERE c.id=?1 AND c.listed AND (NOT c.commons OR ?3)
		AND (existing.role IS NULL OR existing.role='member') GROUP BY c.id`,
		q.id(), q.user, q.flags["commons"]).Scan(&id, &first)
	if err != nil {
		return nil, err
	}
	if err = requireChange(q.db.ExecContext(q, `INSERT INTO community_members VALUES(?1,?2,'member')
		ON CONFLICT(community_id,user_id) DO UPDATE SET role=community_members.role WHERE community_members.role<>'banned'`, id, q.user)); err != nil {
		return nil, err
	}
	q.notifyChannel(first, 0)
	return first, nil
}

func (q *request) editCommunity() (any, error) {
	role, err := q.communityAuthority()
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, forbidden
	}
	var input struct {
		Description string
		Listed      bool
	}
	if err = q.decode(&input); err != nil {
		return nil, err
	}
	input.Description = strings.TrimSpace(input.Description)
	if utf8.RuneCountInString(input.Description) > 280 {
		return nil, invalid("Keep the Community description to 280 characters.")
	}
	if err = requireChange(q.db.ExecContext(q, "UPDATE communities SET description=?1,listed=?2 WHERE id=?3",
		input.Description, input.Listed, q.id())); err != nil {
		return nil, err
	}
	q.notifyCommunity()
	return true, nil
}

func (q *request) communityAuthority() (string, error) {
	var role string
	err := q.db.QueryRowContext(q, `SELECT role FROM community_members m JOIN communities c ON c.id=m.community_id
		WHERE c.id=?1 AND m.user_id=?2 AND (NOT c.commons OR ?3)`, q.id(), q.user, q.flags["commons"]).Scan(&role)
	if err != nil {
		return "", err
	}
	if role != "owner" && role != "moderator" {
		return "", forbidden
	}
	return role, nil
}

func (q *request) replaceInvite() (any, error) {
	role, err := q.communityAuthority()
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, forbidden
	}
	if err = requireChange(q.db.ExecContext(q, "UPDATE communities SET invite=?1 WHERE id=?2", rand.Text(), q.id())); err != nil {
		return nil, err
	}
	q.notifyCommunity()
	return true, nil
}

func (q *request) communityChannel() (any, error) {
	if _, err := q.communityAuthority(); err != nil {
		return nil, err
	}
	var input struct{ Name string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	name, err := cleanChannelName(input.Name)
	if err != nil {
		return nil, err
	}
	var id int64
	err = q.db.QueryRowContext(q, `INSERT INTO channels(name,created_by,community_id,registered,keep_history,conversation_key)
		VALUES(?1,?2,?3,true,true,?4) RETURNING id`, name, q.user, q.id(), rand.Text()).Scan(&id)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(id, 0)
	return id, nil
}

func (q *request) notifyCommunity() {
	q.notify(0, 0, `SELECT user_id FROM community_members WHERE community_id=?1 AND role<>'banned'`, q.id())
}

func (q *request) communityRole() (any, error) {
	var input struct {
		User int64
		Role string
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	actor, err := q.communityAuthority()
	if err != nil {
		return nil, err
	}
	var before string
	if err = q.db.QueryRowContext(q, "SELECT role FROM community_members WHERE community_id=?1 AND user_id=?2", q.id(), input.User).Scan(&before); err != nil {
		return nil, err
	}
	if before == "owner" || input.User == q.user || before == input.Role {
		return nil, forbidden
	}
	switch {
	case input.Role == "banned" && q.flags["ban"] && (actor == "owner" || before == "member"):
		if err = q.endCommunityCalls(q, input.User, q.id()); err != nil {
			return nil, err
		}
	case before == "banned":
		if !q.flags["restoreMember"] || input.Role != "member" || actor != "owner" {
			return nil, forbidden
		}
	case actor == "owner" && q.flags["communityRoles"] && (input.Role == "member" || input.Role == "moderator"):
	default:
		return nil, forbidden
	}
	if err = requireChange(q.db.ExecContext(q, `UPDATE community_members SET role=?1 WHERE community_id=?2 AND user_id=?3 AND role=?4`,
		input.Role, q.id(), input.User, before)); err != nil {
		return nil, err
	}
	q.notifyCommunity()
	if input.Role == "banned" {
		q.notifyUser(input.User)
	}
	return true, nil
}

func (s *server) handoffCommons(ctx context.Context, from, to int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = requireChange(tx.ExecContext(ctx, `UPDATE community_members SET role='member' WHERE user_id=?1 AND role='owner'
		AND community_id IN (SELECT id FROM communities WHERE commons)`, from)); err != nil {
		return err
	}
	if err = requireChange(tx.ExecContext(ctx, `INSERT INTO community_members SELECT id,?1,'owner' FROM communities WHERE commons
		ON CONFLICT(community_id,user_id) DO UPDATE SET role='owner' WHERE community_members.role<>'banned'`, to)); err != nil {
		return err
	}
	return tx.Commit()
}

func (q *request) communityState(s *snapshot) error {
	s.Communities = []map[string]any{}
	s.Discoveries = []map[string]any{}
	s.Bans = []map[string]any{}
	if !q.flags["communities"] || q.guestSession {
		return nil
	}
	var err error
	s.Communities, err = q.list(`SELECT b.id,b.name,b.commons,b.description,b.listed,m.role,
		CASE WHEN ?2 THEN b.invite ELSE '' END AS invite
		FROM communities b JOIN community_members m ON b.id=m.community_id
		WHERE m.user_id=?1 AND m.role<>'banned' AND (NOT b.commons OR ?3) ORDER BY b.id`,
		q.user, q.flags["copyInvite"], q.flags["commons"])
	if err != nil {
		return err
	}
	s.Discoveries, err = q.list(`SELECT c.id,c.name,c.description,
		(SELECT count(*) FROM community_members WHERE community_id=c.id AND role<>'banned') AS members
		FROM communities c WHERE c.listed AND (NOT c.commons OR ?2)
		AND NOT EXISTS(SELECT 1 FROM community_members WHERE community_id=c.id AND user_id=?1)
		ORDER BY c.name`, q.user, q.flags["commons"])
	if err != nil || !q.flags["restoreMember"] {
		return err
	}
	s.Bans, err = q.list(`SELECT b.community_id,u.id,u.primary_nickname AS name FROM community_members b
		JOIN users u ON u.id=b.user_id JOIN community_members actor ON actor.community_id=b.community_id
		JOIN communities c ON c.id=b.community_id
		WHERE actor.user_id=?1 AND actor.role='owner' AND b.role='banned' AND (NOT c.commons OR ?2)`, q.user, q.flags["commons"])
	return err
}
