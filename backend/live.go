package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/redis/go-redis/v9"
)

func feed(user int) string { return fmt.Sprintf("live:%d", user) }

func (q *request) notifySpace(space int) {
	q.notify(0, 0, "SELECT user_id FROM memberships WHERE space_id=$1", space)
}

func (q *request) notifyChannel(channel, sender int) {
	q.notify(channel, sender, "SELECT user_id FROM access WHERE channel_id=$1", channel)
}

func (q *request) notifyPeers() {
	q.notify(0, 0, `SELECT DISTINCT b.user_id FROM access a JOIN access b USING(channel_id) WHERE a.user_id=$1`, q.user)
}

// Send only a change signal. Each client fetches its own authorized snapshot.
func (q *request) notify(channel, sender int, query string, arg int) {
	rows, err := q.db.Query(q, query, arg)
	if err != nil {
		log.Print(err)
		return
	}
	users, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		log.Print(err)
		return
	}
	data, _ := json.Marshal(map[string]int{"channel": channel, "sender": sender})
	p := q.cache.Pipeline()
	for _, user := range users {
		p.Publish(q, feed(user), data)
	}
	if _, err = p.Exec(q); err != nil {
		log.Print("live update: ", err)
	}
}

func onlineRange(now time.Time) *redis.ZRangeBy {
	return &redis.ZRangeBy{Min: strconv.FormatInt(now.Add(-45*time.Second).Unix(), 10), Max: "+inf"}
}

func (q *request) heartbeat(ctx context.Context) error {
	now := time.Now()
	p := q.cache.Pipeline()
	p.ZRemRangeByScore(ctx, "online", "-inf", onlineRange(now).Min)
	p.ZAdd(ctx, "online", redis.Z{Score: float64(now.Unix()), Member: q.user})
	_, err := p.Exec(ctx)
	return err
}

func (q *request) live() (any, error) {
	sub := q.cache.Subscribe(q, feed(q.user))
	defer sub.Close()
	if _, err := sub.Receive(q); err != nil {
		return nil, err
	}
	conn, err := websocket.Accept(q.w, q.r, nil)
	if err != nil {
		log.Print("socket: ", err)
		return nil, nil
	}
	defer conn.CloseNow()
	ctx := conn.CloseRead(q)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	updates := sub.Channel()
	if err := q.heartbeat(ctx); err != nil {
		log.Print(err)
		return nil, nil
	}
	q.notifyPeers()
	for {
		var payload string
		select {
		case <-ctx.Done():
			return nil, nil
		case msg, ok := <-updates:
			if !ok {
				return nil, nil
			}
			payload = msg.Payload
		case <-ticker.C:
			if _, err := q.identity(); err != nil {
				return nil, nil
			}
			if err := q.heartbeat(ctx); err != nil {
				log.Print(err)
				return nil, nil
			}
			payload = "{}"
		}
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := conn.Write(writeCtx, websocket.MessageText, []byte(payload))
		cancel()
		if err != nil {
			return nil, nil
		}
	}
}
