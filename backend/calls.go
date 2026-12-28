package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const callHost = "calls:7880"

type callService struct {
	key, secret string
	port        int
}

func loadCallService() (*callService, error) {
	keys, err := os.ReadFile("/calls/keys")
	if err != nil {
		return nil, err
	}
	key, secret, ok := strings.Cut(strings.TrimSpace(string(keys)), ": ")
	port, err := strconv.Atoi(os.Getenv("CHAIM_LIVEKIT_SIGNAL_PORT"))
	if !ok || key == "" || len(secret) < 32 || err != nil || port < 1 || port > 65535 {
		return nil, errors.New("invalid call service configuration")
	}
	return &callService{key, secret, port}, nil
}

func (m *callService) token(subject, name string, video map[string]any) (string, error) {
	now := time.Now()
	claims := jwt.MapClaims{"iss": m.key, "sub": subject, "name": name, "nbf": now.Unix(), "exp": now.Add(2 * time.Minute).Unix(), "video": video}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(m.secret))
}

func sources(f features) []string {
	allowed := []string{"microphone"}
	if f["camera"] {
		allowed = append(allowed, "camera")
	}
	if f["screen"] {
		allowed = append(allowed, "screen_share", "screen_share_audio")
	}
	return allowed
}

func (q *request) callToken() (string, error) {
	if !q.flags["calls"] || q.media == nil {
		return "", forbidden
	}
	var display string
	err := q.db.QueryRowContext(q, `SELECT CASE WHEN ?3 THEN u.display ELSE u.username END
		FROM users u JOIN access a ON a.user_id=u.id WHERE a.channel_id=?1 AND u.id=?2 AND a.can_send`,
		q.id(), q.user, q.flags["displayNames"]).Scan(&display)
	if err != nil {
		return "", err
	}
	return q.media.token(fmt.Sprintf("user-%d", q.user), display, map[string]any{
		"room": fmt.Sprintf("channel-%d", q.id()), "roomJoin": true, "canPublish": true,
		"canPublishSources": sources(q.flags), "canSubscribe": true, "canPublishData": false,
	})
}

func (q *request) call() (any, error) {
	token, err := q.callToken()
	if err != nil {
		return nil, err
	}
	return map[string]any{"token": token, "port": q.media.port}, nil
}

// LiveKit's own signaling port stays internal. Reauthorize upgrades and
// reconnects so a previously issued or refreshed token cannot bypass a ban.
func (s *server) serveSignal() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/media/{id}/{path...}", s.handle(true, (*request).signal))
	srv := http.Server{Addr: ":7880", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

func (q *request) signal() (any, error) {
	origin, err := url.Parse(q.r.Header.Get("Origin"))
	host, _, splitErr := net.SplitHostPort(q.r.Host)
	if err != nil || splitErr != nil || origin.Hostname() != host || origin.Port() != os.Getenv("CHAIM_HTTP_PORT") {
		return nil, forbidden
	}
	path := q.r.PathValue("path")
	switch path {
	case "rtc", "rtc/v1", "rtc/validate", "rtc/v1/validate":
	default:
		return nil, forbidden
	}
	token, err := q.callToken()
	if err != nil {
		return nil, err
	}
	proxy := httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			req := pr.Out
			req.URL.Scheme, req.URL.Host, req.URL.Path, req.URL.RawPath = "http", callHost, "/"+path, ""
			req.Host = callHost
			req.Header.Del("Cookie")
			req.Header.Del("Authorization")
			params := req.URL.Query()
			params.Set("access_token", token)
			req.URL.RawQuery = params.Encode()
		},
		ModifyResponse: func(*http.Response) error {
			q.unlock()
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Call service unavailable", http.StatusBadGateway)
		},
	}
	proxy.ServeHTTP(q.w, q.r)
	return nil, nil
}

var callFailure = problem{503, "Could not update the call service. Check LiveKit and try again."}

func (m *callService) rpc(ctx context.Context, method, room string, input map[string]any, result any) error {
	video := map[string]any{"roomList": true, "roomCreate": true}
	if room != "" {
		video["roomAdmin"], video["room"] = true, room
		input["room"] = room
	}
	token, err := m.token("chaim", "", video)
	if err != nil {
		return err
	}
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, "POST", "http://"+callHost+"/twirp/livekit.RoomService/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return callFailure
	}
	defer res.Body.Close()
	if res.StatusCode == 404 && room != "" {
		return nil // The participant or room has already left.
	}
	if res.StatusCode != 200 || result != nil && json.NewDecoder(res.Body).Decode(result) != nil {
		log.Printf("LiveKit %s failed: %d", method, res.StatusCode)
		return callFailure
	}
	return nil
}

func (s *server) eachRoom(ctx context.Context, fn func(string, int64) error) error {
	if s.media == nil {
		return nil
	}
	var result struct{ Rooms []struct{ Name string } }
	if err := s.media.rpc(ctx, "ListRooms", "", map[string]any{}, &result); err != nil {
		return err
	}
	for _, room := range result.Rooms {
		id, err := strconv.ParseInt(strings.TrimPrefix(room.Name, "channel-"), 10, 64)
		if err == nil && strings.HasPrefix(room.Name, "channel-") {
			if err = fn(room.Name, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *server) endChannelCall(ctx context.Context, user, channel int64) error {
	if s.media == nil {
		return nil
	}
	return s.media.rpc(ctx, "RemoveParticipant", fmt.Sprintf("channel-%d", channel),
		map[string]any{"identity": fmt.Sprintf("user-%d", user)}, nil)
}

func (s *server) endCallsFor(ctx context.Context, user int64) error {
	return s.eachRoom(ctx, func(_ string, id int64) error { return s.endChannelCall(ctx, user, id) })
}

func (s *server) endCommunityCalls(ctx context.Context, user, community int64) error {
	return s.eachRoom(ctx, func(_ string, id int64) error {
		var belongs bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM channels WHERE id=?1 AND community_id=?2)", id, community).Scan(&belongs); err != nil {
			return err
		}
		if belongs {
			return s.endChannelCall(ctx, user, id)
		}
		return nil
	})
}

func (s *server) closeRooms(ctx context.Context) error {
	return s.eachRoom(ctx, func(name string, _ int64) error {
		return s.media.rpc(ctx, "DeleteRoom", name, map[string]any{}, nil)
	})
}

func (q *request) applyCallPolicy(tx *transaction, next features, endGuests bool) error {
	if !q.flags["calls"] {
		return nil
	}
	if !next["calls"] {
		return q.closeRooms(q)
	}
	mediaChanged := next["camera"] != q.flags["camera"] || next["screen"] != q.flags["screen"]
	needed := mediaChanged || endGuests || next["dmFriends"] && (!q.flags["dmFriends"] || !next["friends"])
	for _, key := range []string{"standalone", "direct", "groups", "communities", "commons", "guestDMs"} {
		needed = needed || q.flags[key] && !next[key]
	}
	if !needed {
		return nil
	}
	return q.revalidateCalls(q, tx, next, mediaChanged)
}

func (s *server) revalidateCalls(ctx context.Context, db rowQuery, next features, mediaChanged bool) error {
	return s.eachRoom(ctx, func(room string, channel int64) error {
		var result struct{ Participants []struct{ Identity string } }
		if err := s.media.rpc(ctx, "ListParticipants", room, map[string]any{}, &result); err != nil {
			return err
		}
		for _, p := range result.Participants {
			user, err := strconv.ParseInt(strings.TrimPrefix(p.Identity, "user-"), 10, 64)
			if err != nil {
				return callFailure
			}
			var allowed bool
			if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM access a JOIN sessions x ON x.user_id=a.user_id
				WHERE a.user_id=?1 AND a.channel_id=?2 AND a.can_send AND x.expires>datetime('now','subsec'))`, user, channel).Scan(&allowed); err != nil {
				return err
			}
			if !allowed {
				if err = s.endChannelCall(ctx, user, channel); err != nil {
					return err
				}
			} else if mediaChanged {
				allowedSources := sources(next)
				for i, src := range allowedSources {
					allowedSources[i] = strings.ToUpper(src)
				}
				if err = s.media.rpc(ctx, "UpdateParticipant", room, map[string]any{
					"identity": p.Identity, "permission": map[string]any{"canSubscribe": true, "canPublish": true,
						"canPublishSources": allowedSources, "canPublishData": false},
				}, nil); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
