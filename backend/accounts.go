package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const sessionName = "chaim_session"

var username = regexp.MustCompile(`^[a-z0-9_]{1,24}$`)

type credentials struct {
	Username string `json:"nickname"`
	Password string `json:"password"`
	Invite   string `json:"invite"`
}

func (q *request) limitAuth() error {
	host, _, err := net.SplitHostPort(q.r.RemoteAddr)
	if err != nil {
		return err
	}
	key := "auth:" + host + ":" + time.Now().UTC().Format("200601021504")
	attempts, err := q.cache.Incr(q, key).Result()
	if err != nil {
		return err
	}
	if attempts == 1 {
		if err := q.cache.Expire(q, key, 2*time.Minute).Err(); err != nil {
			return err
		}
	}
	if attempts > 30 {
		return problem{429, "Too many attempts. Try again in a minute."}
	}
	return nil
}

func validateNick(nick string) (string, error) {
	nick = strings.TrimPrefix(strings.TrimSpace(nick), "#")
	nick = strings.ToLower(nick)
	if !username.MatchString(nick) {
		return "", invalid("Use 1-24 letters, digits or underscores for a nickname.")
	}
	return nick, nil
}

func (q *request) credentials() (credentials, error) {
	var c credentials
	if err := q.limitAuth(); err != nil {
		return c, err
	}
	if err := q.decode(&c); err != nil {
		return c, err
	}
	return validatedCredentials(c)
}

func validatedCredentials(c credentials) (credentials, error) {
	nick, err := validateNick(c.Username)
	if err != nil {
		return c, err
	}
	c.Username = nick
	if utf8.RuneCountInString(c.Password) < 10 || len(c.Password) > 72 {
		return c, invalid("Use at least 10 characters and at most 72 bytes for your password.")
	}
	return c, nil
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func claimNickname(ctx context.Context, tx *transaction, nick string, userID int64) error {
	var previous int64
	err := tx.QueryRowContext(ctx, "SELECT user_id FROM nickname_claims WHERE nickname=?1", nick).Scan(&previous)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err == nil && previous != userID {
		fallback := "g" + strconv.FormatInt(previous, 36) + "_" + rand.Text()[:6]
		if _, err = tx.ExecContext(ctx, `UPDATE users SET
			display=CASE WHEN display=username THEN ?2 ELSE display END,username=?2 WHERE id=?1`,
			previous, fallback); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE nickname_claims SET nickname=?2,
			expires=datetime('now','+2 minutes','subsec') WHERE nickname=?1`, nick, fallback)
		if err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO nickname_claims(nickname,user_id,expires)
		VALUES(?1,?2,datetime('now','+2 minutes','subsec'))
		ON CONFLICT(nickname) DO UPDATE SET expires=excluded.expires`, nick, userID)
	return err
}

func (q *request) cookie(value string, age int) {
	if q.socket {
		return
	}
	http.SetCookie(q.w, &http.Cookie{Name: sessionName, Value: value, Path: "/api", HttpOnly: true, Secure: q.r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (q *request) startSession(guest bool) error {
	token := rand.Text()
	expiry := "+7 days"
	if guest {
		expiry = "+2 minutes"
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(q, `INSERT INTO sessions(digest,user_id,guest,expires)
		VALUES(?1,?2,?3,datetime('now',?4,'subsec'))`, digest(token), q.user, guest, expiry); err != nil {
		return err
	}
	var nick string
	if err = tx.QueryRowContext(q, "SELECT username FROM users WHERE id=?1", q.user).Scan(&nick); err != nil {
		return err
	}
	if err = claimNickname(q, tx, nick, q.user); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	age := 7 * 24 * 60 * 60
	if guest {
		age = 30 * 24 * 60 * 60
	}
	q.cookie(token, age)
	return nil
}

func (q *request) guest() (any, error) {
	if err := q.limitAuth(); err != nil {
		return nil, err
	}
	var input struct{ Nickname string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	nick, err := validateNick(input.Nickname)
	if err != nil {
		return nil, err
	}
	var protected bool
	err = q.db.QueryRowContext(q, `SELECT coalesce(u.enforce_identification,false) FROM registered_nicknames n
		JOIN users u ON u.id=n.user_id WHERE n.nickname=?1`, nick).Scan(&protected)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if protected {
		return nil, problem{409, "That nickname requires its registered owner to identify."}
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(q, "INSERT INTO users(username,display,account_key) VALUES(?1,?1,?2) RETURNING id", nick, rand.Text()).Scan(&q.user)
	if err != nil {
		return nil, err
	}
	token := rand.Text()
	if _, err = tx.ExecContext(q, `INSERT INTO sessions(digest,user_id,guest,expires)
		VALUES(?1,?2,true,datetime('now','+2 minutes','subsec'))`, digest(token), q.user); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, `INSERT INTO nickname_claims(nickname,user_id,expires)
		VALUES(?1,?2,datetime('now','+2 minutes','subsec'))`, nick, q.user); uniqueConflict(err) {
		return nil, problem{409, "That nickname is already in use."}
	} else if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.cookie(token, 30*24*60*60)
	return true, nil
}

func (q *request) register() (any, error) {
	c, err := q.credentials()
	if err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = q.createAccount(tx, c.Username, hash, rand.Text()); err != nil {
		return nil, err
	}
	if q.flags["inviteRegistration"] {
		result, consume := tx.ExecContext(q, `UPDATE account_invites SET used_by=?1
			WHERE code=?2 AND used_by IS NULL AND expires>datetime('now','subsec')`, q.user, strings.TrimSpace(c.Invite))
		if consume != nil {
			return nil, consume
		}
		if err = requireChange(result, nil); err != nil {
			return nil, invalid("Enter a valid, unused account invitation.")
		}
	}
	token := rand.Text()
	if _, err = tx.ExecContext(q, `INSERT INTO sessions(digest,user_id,guest,expires)
		VALUES(?1,?2,false,datetime('now','+7 days','subsec'))`, digest(token), q.user); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.cookie(token, 7*24*60*60)
	return true, nil
}

func (q *request) accountInvite() (any, error) {
	if !q.may(accounts) {
		return nil, forbidden
	}
	_, err := q.db.ExecContext(q, `INSERT INTO account_invites(code,created_by,expires)
		VALUES(?1,?2,datetime('now','+7 days','subsec'))`, rand.Text(), q.user)
	return true, err
}

func (q *request) createAccount(tx *transaction, nick string, hash []byte, key string) error {
	err := tx.QueryRowContext(q, `INSERT INTO users(username,display,password,primary_nickname,account_key)
		VALUES(?1,?1,?2,?1,?3) RETURNING id`, nick, hash, key).Scan(&q.user)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(q, "INSERT INTO registered_nicknames(nickname,user_id) VALUES(?1,?2)", nick, q.user); err != nil {
		return err
	}
	if autoEnroll(q.flags) {
		if err = enroll(q, tx, q.user); err != nil {
			return err
		}
	}
	return claimNickname(q, tx, nick, q.user)
}

func (q *request) login() (any, error) {
	c, err := q.credentials()
	if err != nil {
		return nil, err
	}
	var hash []byte
	err = q.db.QueryRowContext(q, `SELECT u.id,u.password,u.account_key FROM registered_nicknames n
		JOIN users u ON u.id=n.user_id WHERE n.nickname=?1`, c.Username).Scan(&q.user, &hash, &q.key)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil || q.control.Disabled[q.key] {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return nil, problem{401, "Incorrect nickname or password."}
	}
	if _, err := q.db.ExecContext(q, "UPDATE users SET username=?1 WHERE id=?2", c.Username, q.user); err != nil {
		return nil, err
	}
	if err := q.startSession(false); err != nil {
		return nil, err
	}
	if q.control.admin(q.key) && !q.control.Admins[q.key] {
		next := q.control.clone()
		next.Admins[q.key] = true
		if err := q.saveControl(next); err != nil {
			return nil, err
		}
	}
	return true, nil
}

func (q *request) identity() (int64, error) {
	c, err := q.r.Cookie(sessionName)
	if err != nil {
		return 0, signedOut
	}
	var id int64
	var guest bool
	ctx, cancel := context.WithTimeout(q.Context, 8*time.Second)
	defer cancel()
	err = q.db.QueryRowContext(ctx, `UPDATE sessions SET expires=datetime('now',CASE WHEN guest THEN '+2 minutes' ELSE '+7 days' END,'subsec')
		WHERE digest=?1 AND expires>datetime('now','subsec')
		RETURNING user_id,guest`, digest(c.Value)).Scan(&id, &guest)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, signedOut
	}
	if err != nil {
		return 0, err
	}
	q.session = digest(c.Value)
	var protected bool
	if err = q.db.QueryRowContext(ctx, `SELECT coalesce(n.enforce_identification AND n.id<>u.id,false),u.account_key,u.staff
		FROM users u LEFT JOIN registered_nicknames rn ON rn.nickname=u.username
		LEFT JOIN users n ON n.id=rn.user_id WHERE u.id=?1`, id).Scan(&protected, &q.key, &q.staff); err != nil {
		return 0, err
	}
	q.guestSession = guest
	if appointed, ok := q.control.Staff[q.key]; ok {
		q.staff = appointed
	}
	if q.control.Disabled[q.key] || guest && !q.flags["guests"] {
		return 0, signedOut
	}
	if protected && guest {
		if _, err = q.db.ExecContext(ctx, "DELETE FROM sessions WHERE digest=?1", q.session); err != nil {
			return 0, err
		}
		q.cookie("", -1)
		return 0, signedOut
	}
	if _, err = q.db.ExecContext(ctx, "UPDATE nickname_claims SET expires=datetime('now','+2 minutes','subsec') WHERE user_id=?1", id); err != nil {
		return 0, err
	}
	if guest {
		q.cookie(c.Value, 30*24*60*60)
	}
	return id, nil
}

func (q *request) identify() (any, error) {
	var c credentials
	if err := q.decode(&c); err != nil {
		return nil, err
	}
	nick, err := validateNick(c.Username)
	if err != nil {
		return nil, err
	}
	if err = q.limitAuth(); err != nil {
		return nil, err
	}
	var account int64
	var hash []byte
	var key string
	err = q.db.QueryRowContext(q, `SELECT u.id,u.password,u.account_key FROM registered_nicknames n
		JOIN users u ON u.id=n.user_id WHERE n.nickname=?1`, nick).Scan(&account, &hash, &key)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil || q.control.Disabled[key] {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return nil, problem{401, "Incorrect nickname or password."}
	}
	cookie, err := q.r.Cookie(sessionName)
	if err != nil {
		return nil, signedOut
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(q, "UPDATE users SET username=?1 WHERE id=?2", nick, account); err != nil {
		return nil, err
	}
	token, err := q.identifySession(tx, q.user, account, cookie.Value)
	if err != nil {
		return nil, err
	}
	if err = claimNickname(q, tx, nick, account); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if account != q.user {
		q.notifyUser(q.user)
	}
	q.cookie(token, 7*24*60*60)
	q.user = account
	return true, nil
}

func (q *request) identifySession(tx *transaction, current, owner int64, token string) (string, error) {
	next := token
	if current != owner {
		if err := q.endCallsFor(q, current); err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(q, `INSERT INTO channel_members(channel_id,user_id,role)
			SELECT channel_id,?2,'member' FROM channel_members m JOIN channels c ON c.id=m.channel_id
			WHERE user_id=?1 AND c.direct_key IS NULL AND c.community_id IS NULL AND NOT c.private_group
			AND 'standalone' NOT IN (SELECT feature FROM disabled)
			ON CONFLICT(channel_id,user_id) DO NOTHING`, current, owner); err != nil {
			return "", err
		}
		next = rand.Text()
	}
	err := requireChange(tx.ExecContext(q, `UPDATE sessions SET user_id=?1,guest=false,
		expires=datetime('now','+7 days','subsec'),digest=?2 WHERE digest=?3 AND user_id=?4`,
		owner, digest(next), digest(token), current))
	return next, err
}

func (q *request) nick() (any, error) {
	var input struct{ Nickname string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	nick, err := validateNick(input.Nickname)
	if err != nil {
		return nil, err
	}
	var protected bool
	err = q.db.QueryRowContext(q, `SELECT coalesce(u.enforce_identification,false) FROM registered_nicknames n
		JOIN users u ON u.id=n.user_id WHERE n.nickname=?1 AND n.user_id<>?2`, nick, q.user).Scan(&protected)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if protected {
		return nil, problem{409, "That nickname requires its registered owner to identify."}
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(q, "DELETE FROM nickname_claims WHERE user_id=?1", q.user); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, `UPDATE users SET username=?1,display=?1 WHERE id=?2`, nick, q.user); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(q, `INSERT INTO nickname_claims(nickname,user_id,expires)
		VALUES(?1,?2,datetime('now','+2 minutes','subsec'))`, nick, q.user); uniqueConflict(err) {
		return nil, problem{409, "That nickname is already in use."}
	} else if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.notifyPeers()
	return true, nil
}

func (q *request) registerNick() (any, error) {
	if q.guestSession && !q.flags["registration"] || !q.guestSession && !q.flags["extraNicks"] {
		return nil, forbidden
	}
	if err := q.limitAuth(); err != nil {
		return nil, err
	}
	var input struct{ Nickname, Password string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	nick := ""
	var err error
	if strings.TrimSpace(input.Nickname) != "" {
		nick, err = validateNick(input.Nickname)
		if err != nil {
			return nil, err
		}
	}
	var hash []byte
	var current string
	if err = q.db.QueryRowContext(q, "SELECT username,password FROM users WHERE id=?1", q.user).Scan(&current, &hash); err != nil {
		return nil, err
	}
	if nick == "" {
		nick = current
	}
	if len(hash) == 0 {
		if nick != current {
			return nil, invalid("A guest can register only the nickname they are currently using.")
		}
		if utf8.RuneCountInString(input.Password) < 10 || len(input.Password) > 72 {
			return nil, invalid("Use at least 10 characters and at most 72 bytes for your password.")
		}
		hash, err = bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		tx, err := q.db.BeginTx(q, nil)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(q, `UPDATE users SET password=?1,primary_nickname=username WHERE id=?2`, hash, q.user); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(q, "INSERT INTO registered_nicknames(nickname,user_id) VALUES(?1,?2)", nick, q.user); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(q, `UPDATE sessions SET guest=false,expires=datetime('now','+7 days','subsec') WHERE digest=?1`, q.session); err != nil {
			return nil, err
		}
		if autoEnroll(q.flags) {
			if err = enroll(q, tx, q.user); err != nil {
				return nil, err
			}
		}
		if err = tx.Commit(); err != nil {
			return nil, err
		}
		if cookie, cookieErr := q.r.Cookie(sessionName); cookieErr == nil {
			q.cookie(cookie.Value, 7*24*60*60)
		}
		return true, nil
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(input.Password)) != nil {
		return nil, problem{401, "Incorrect password."}
	}
	_, err = q.db.ExecContext(q, "INSERT INTO registered_nicknames(nickname,user_id) VALUES(?1,?2)", nick, q.user)
	if err != nil {
		return nil, err
	}
	return true, nil
}

func (q *request) recoverNick() (any, error) {
	var c credentials
	if err := q.decode(&c); err != nil {
		return nil, err
	}
	nick, err := validateNick(c.Username)
	if err != nil {
		return nil, err
	}
	if err = q.limitAuth(); err != nil {
		return nil, err
	}
	var owner int64
	var hash []byte
	var key string
	err = q.db.QueryRowContext(q, `SELECT u.id,u.password,u.account_key FROM registered_nicknames n
		JOIN users u ON u.id=n.user_id WHERE n.nickname=?1`, nick).Scan(&owner, &hash, &key)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil || q.control.Disabled[key] {
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		return nil, problem{401, "Incorrect nickname or password."}
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(q, "UPDATE users SET username=?1 WHERE id=?2", nick, owner); err != nil {
		return nil, err
	}
	cookie, cookieErr := q.r.Cookie(sessionName)
	var current int64
	if cookieErr == nil {
		err = tx.QueryRowContext(q, "SELECT user_id FROM sessions WHERE digest=?1 AND expires>datetime('now','subsec')", digest(cookie.Value)).Scan(&current)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		err = nil
	}
	if current != 0 {
		cookie.Value, err = q.identifySession(tx, current, owner, cookie.Value)
		if err != nil {
			return nil, err
		}
	} else {
		token := rand.Text()
		if _, err = tx.ExecContext(q, `INSERT INTO sessions(digest,user_id,guest,expires)
			VALUES(?1,?2,false,datetime('now','+7 days','subsec'))`, digest(token), owner); err != nil {
			return nil, err
		}
		cookie = &http.Cookie{Value: token}
	}
	if err = claimNickname(q, tx, nick, owner); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	if current != 0 && current != owner {
		q.notifyUser(current)
	}
	q.cookie(cookie.Value, 7*24*60*60)
	return true, nil
}

func (q *request) logout() (any, error) {
	c, err := q.r.Cookie(sessionName)
	if err != nil {
		return nil, signedOut
	}
	if err = q.endCallsFor(q, q.user); err != nil {
		return nil, err
	}
	if _, err = q.db.ExecContext(q, "DELETE FROM sessions WHERE digest=?1", digest(c.Value)); err != nil {
		return nil, err
	}
	if err = q.cache.ZRem(q, "online", strconv.FormatInt(q.user, 10)).Err(); err != nil {
		return nil, err
	}
	q.notifyPeers()
	q.notifyUser(q.user)
	q.cookie("", -1)
	return true, nil
}

func (q *request) profile() (any, error) {
	var input struct {
		Display, Bio, PrimaryNickname, Presence, Status string
		EnforceIdentification                           *bool
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if q.guestSession || input.EnforceIdentification != nil && !q.flags["identification"] ||
		input.PrimaryNickname != "" && !q.flags["extraNicks"] {
		return nil, forbidden
	}
	input.Display = strings.TrimSpace(input.Display)
	input.Status = strings.TrimSpace(input.Status)
	if input.Presence == "" {
		input.Presence = "online"
	}
	if input.Display == "" || utf8.RuneCountInString(input.Display) > 32 ||
		utf8.RuneCountInString(input.Bio) > 160 || utf8.RuneCountInString(input.Status) > 80 {
		return nil, invalid("Enter a display name (1-32 characters), a bio up to 160 characters and a status up to 80 characters.")
	}
	switch input.Presence {
	case "online", "idle", "focus", "dnd", "invisible":
	default:
		return nil, invalid("Choose a valid presence.")
	}
	if input.PrimaryNickname != "" {
		nick, err := validateNick(input.PrimaryNickname)
		if err != nil {
			return nil, err
		}
		var owned bool
		if err = q.db.QueryRowContext(q, "SELECT EXISTS(SELECT 1 FROM registered_nicknames WHERE nickname=?1 AND user_id=?2)", nick, q.user).Scan(&owned); err != nil {
			return nil, err
		}
		if !owned {
			return nil, invalid("Your primary nickname must be registered to your account.")
		}
		input.PrimaryNickname = nick
	}
	_, err := q.db.ExecContext(q, `UPDATE users SET display=?1,bio=?2,
		primary_nickname=coalesce(nullif(?3,''),primary_nickname),enforce_identification=coalesce(?4,enforce_identification),
		presence=?5,status=?6 WHERE id=?7 AND password IS NOT NULL`,
		input.Display, input.Bio, input.PrimaryNickname, input.EnforceIdentification,
		input.Presence, input.Status, q.user)
	if err == nil {
		q.notifyPeers()
	}
	return true, err
}
