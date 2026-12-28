package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"
)

func feed(user int64) string { return fmt.Sprintf("live:%d", user) }

func (q *request) notifyChannel(channel, sender int64) {
	q.notify(channel, sender, "SELECT user_id FROM access WHERE channel_id=?1", channel)
}

func (q *request) notifyPeers() {
	q.notify(0, 0, `SELECT DISTINCT b.user_id FROM access a JOIN access b USING(channel_id) WHERE a.user_id=?1`, q.user)
}

func (q *request) notifyUser(id int64) {
	if err := q.cache.Publish(q, feed(id), "{}").Err(); err != nil {
		log.Print("Could not notify member")
	}
}

// Send only a change signal. Each client fetches its own authorized snapshot.
func (q *request) notify(channel, sender int64, query string, arg int64) {
	ctx, cancel := context.WithTimeout(q, 8*time.Second)
	defer cancel()
	rows, err := q.db.QueryContext(ctx, query, arg)
	if err != nil {
		log.Printf("live query failed (%T)", err)
		return
	}
	defer rows.Close()
	data, _ := json.Marshal(map[string]int64{"channel": channel, "sender": sender})
	p := q.cache.Pipeline()
	for rows.Next() {
		var user int64
		if err := rows.Scan(&user); err != nil {
			log.Print(err)
			return
		}
		p.Publish(ctx, feed(user), data)
	}
	if err := rows.Err(); err != nil {
		log.Print(err)
		return
	}
	if _, err = p.Exec(ctx); err != nil {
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
	p.ZAdd(ctx, "online", redis.Z{Score: float64(now.Unix()), Member: strconv.FormatInt(q.user, 10)})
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
	q.socket = true
	ctx := conn.CloseRead(q)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	updates := sub.Channel()
	if err := q.heartbeat(ctx); err != nil {
		log.Print(err)
		return nil, nil
	}
	q.notifyPeers()
	changes := q.changed
	q.unlock()
	for {
		payload := "{}"
		heartbeat := false
		select {
		case <-ctx.Done():
			return nil, nil
		case msg, ok := <-updates:
			if !ok {
				return nil, nil
			}
			payload = msg.Payload
		case <-ticker.C:
			heartbeat = true
		case <-changes:
		}
		q.gate.RLock()
		if heartbeat || changes != q.changed || payload == "{}" {
			before := q.key
			id, err := q.identity()
			if err != nil || id != q.user || before != q.key {
				q.gate.RUnlock()
				return nil, nil
			}
			if heartbeat && q.heartbeat(ctx) != nil {
				q.gate.RUnlock()
				log.Print("Presence heartbeat failed")
				return nil, nil
			}
			if changes != q.changed {
				changes = q.changed
				payload = "{}"
			}
		}
		q.gate.RUnlock()
		writeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := conn.Write(writeCtx, websocket.MessageText, []byte(payload))
		cancel()
		if err != nil {
			return nil, nil
		}
	}
}
