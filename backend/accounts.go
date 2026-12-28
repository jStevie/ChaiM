package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const sessionName = "chaim_session"

var username = regexp.MustCompile(`^[a-z0-9_]{3,24}$`)

type credentials struct {
	Username string
	Password string
}

func (q *request) credentials() (credentials, error) {
	var c credentials
	host, _, err := net.SplitHostPort(q.r.RemoteAddr)
	if err != nil {
		return c, err
	}
	key := "auth:" + host + ":" + time.Now().UTC().Format("200601021504")
	attempts, err := q.cache.Incr(q, key).Result()
	if err != nil {
		return c, err
	}
	if attempts == 1 {
		if err := q.cache.Expire(q, key, 2*time.Minute).Err(); err != nil {
			return c, err
		}
	}
	if attempts > 30 {
		return c, problem{429, "Too many attempts. Try again in a minute."}
	}
	if err := q.decode(&c); err != nil {
		return c, err
	}
	c.Username = strings.ToLower(strings.TrimSpace(c.Username))
	if !username.MatchString(c.Username) {
		return c, invalid("Use 3-24 letters, digits or underscores for your username.")
	}
	if utf8.RuneCountInString(c.Password) < 10 || len(c.Password) > 72 {
		return c, invalid("Use at least 10 characters and at most 72 bytes for your password.")
	}
	return c, nil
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
	tx, err := q.db.Begin(q)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(q)
	if _, err = tx.Exec(q, "SELECT id FROM spaces WHERE id=1 FOR UPDATE"); err != nil {
		return nil, err
	}
	err = tx.QueryRow(q, `INSERT INTO users(username,display,password) VALUES($1,$1,$2) RETURNING id`, c.Username, hash).Scan(&q.user)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(q, `INSERT INTO memberships SELECT 1,$1,
		CASE WHEN EXISTS(SELECT FROM memberships WHERE space_id=1) THEN 'member' ELSE 'owner' END`, q.user)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(q); err != nil {
		return nil, err
	}
	q.notifySpace(1)
	return q.startSession()
}

func (q *request) login() (any, error) {
	c, err := q.credentials()
	if err != nil {
		return nil, err
	}
	var hash []byte
	err = q.db.QueryRow(q, "SELECT id,password FROM users WHERE username=$1", c.Username).Scan(&q.user, &hash)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil {
		return nil, problem{401, "Incorrect username or password."}
	}
	return q.startSession()
}

func digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func (q *request) cookie(value string, age int) {
	http.SetCookie(q.w, &http.Cookie{Name: sessionName, Value: value, Path: "/api", HttpOnly: true, Secure: q.r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: age})
}

func (q *request) startSession() (any, error) {
	token := rand.Text()
	if _, err := q.db.Exec(q, `INSERT INTO sessions(digest,user_id) VALUES($1,$2)`, digest(token), q.user); err != nil {
		return nil, err
	}
	q.cookie(token, 7*86400)
	return true, nil
}

func (q *request) identity() (int, error) {
	c, err := q.r.Cookie(sessionName)
	if err != nil {
		return 0, signedOut
	}
	var id int
	err = q.db.QueryRow(q, "SELECT user_id FROM sessions WHERE digest=$1 AND expires>now()", digest(c.Value)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, signedOut
	}
	return id, err
}

func (q *request) logout() (any, error) {
	c, err := q.r.Cookie(sessionName)
	if err != nil {
		return nil, signedOut
	}
	_, err = q.db.Exec(q, "DELETE FROM sessions WHERE digest=$1 OR expires<=now()", digest(c.Value))
	if err != nil {
		return nil, err
	}
	q.cookie("", -1)
	return true, nil
}

func (q *request) profile() (any, error) {
	var input struct{ Display, Bio string }
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	input.Display = strings.TrimSpace(input.Display)
	if input.Display == "" || utf8.RuneCountInString(input.Display) > 32 || utf8.RuneCountInString(input.Bio) > 160 {
		return nil, invalid("Enter a display name (1-32 characters) and a bio up to 160 characters.")
	}
	_, err := q.db.Exec(q, "UPDATE users SET display=$1,bio=$2 WHERE id=$3", input.Display, input.Bio, q.user)
	if err == nil {
		q.notifyPeers()
	}
	return true, err
}
