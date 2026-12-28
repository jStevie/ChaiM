package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func (q *request) call() (any, error) {
	var display string
	err := q.db.QueryRow(q, `SELECT u.display FROM users u JOIN access a ON a.user_id=u.id
		WHERE a.channel_id=$1 AND u.id=$2`, q.id(), q.user).Scan(&display)
	if err != nil {
		return nil, err
	}
	keys, err := os.ReadFile("/calls/keys")
	if err != nil {
		return nil, err
	}
	key, secret, ok := strings.Cut(strings.TrimSpace(string(keys)), ": ")
	if !ok || key == "" || len(secret) < 32 {
		return nil, errors.New("invalid call service configuration")
	}
	now := time.Now()
	claims := jwt.MapClaims{
		"iss":  key,
		"sub":  fmt.Sprintf("user-%d", q.user),
		"name": display,
		"nbf":  now.Unix(),
		"exp":  now.Add(2 * time.Minute).Unix(),
		"video": map[string]any{
			"room":     fmt.Sprintf("channel-%d", q.id()),
			"roomJoin": true, "canPublish": true, "canSubscribe": true, "canPublishData": false,
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}
