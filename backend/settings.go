package main

import (
	"crypto/rand"
	"encoding/json"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
)

type features map[string]bool
type feature struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Parent string `json:"parent,omitempty"`
}

const (
	accounts      = "Accounts"
	communities   = "Communities"
	channels      = "Channels & messages"
	social        = "Social"
	calls         = "Calls"
	appearance    = "Appearance"
	cacheSection  = "Cache"
	exportSection = "Export"
	backupSection = "Backup"
)

var sections = []string{accounts, communities, channels, social, calls, appearance, cacheSection, exportSection, backupSection}
var switches = map[string][]feature{
	accounts: {
		{"guests", "Allow guest entry", ""},
		{"registration", "Allow public registration", ""},
		{"inviteRegistration", "Require an account invitation to register", "registration"},
		{"nickChanges", "Allow nickname changes", ""},
		{"extraNicks", "Register additional nicknames", ""},
		{"identification", "Let account holders change nickname protection", ""},
		{"recovery", "Offer nickname recovery", ""},
	},
	communities: {
		{"communities", "Enable Communities", ""},
		{"communityBar", "Show Community navigation bar", "communities"},
		{"communityUnread", "Show Community unread counts", "communities"},
		{"createCommunity", "Let registered accounts create Communities", "communities"},
		{"joinCommunity", "Join by invitation", "communities"},
		{"copyInvite", "Show and copy Community invitations", "communities"},
		{"replaceInvite", "Replace invitation codes", "communities"},
		{"commons", "Show ChaiM Commons", "communities"},
		{"autoJoin", "Enroll registered accounts in Commons", "commons"},
		{"communityChannels", "Owners and moderators can create channels", "communities"},
		{"communityRoles", "Owners can manage moderators", "communities"},
		{"ban", "Ban Community members", "communities"},
		{"restoreMember", "Restore banned Community members", "communities"},
	},
	channels: {
		{"standalone", "Top-level channels", ""},
		{"joinCreate", "Create missing channels when joining", "standalone"},
		{"guestCreate", "Guests can create channels", "joinCreate"},
		{"guestModeration", "Guests can exercise channel roles", "standalone"},
		{"registerChannels", "Owners can register channels", "standalone"},
		{"history", "Owners can change history retention", "standalone"},
		{"listings", "ChaiM Staff can list channels for browsing", "standalone"},
		{"commands", "IRC slash commands", ""},
		{"uploads", "Upload files other than GIFs", ""},
		{"gifs", "Upload local GIFs", ""},
		{"reactions", "Show and add reactions", ""},
		{"replies", "Reply to messages", ""},
		{"mentions", "Highlight and count @nickname mentions", ""},
		{"formatting", "Text formatting and clickable links", ""},
		{"pins", "Pin messages", ""},
	},
	social: {
		{"friends", "Friends", ""},
		{"requests", "Send and accept friend requests", "friends"},
		{"direct", "One-to-one private messages", ""},
		{"nicknameDMs", "Message a current nickname", "direct"},
		{"guestDMs", "Private messages with guests", "direct"},
		{"offline", "Queue messages for offline recipients", "direct"},
		{"dmFriends", "Require accepted friends for private messages", "direct"},
		{"groups", "Named private groups", ""},
		{"groupFriends", "Require friends for group invitations", "groups"},
	},
	calls: {
		{"calls", "Voice calls", ""},
		{"camera", "Camera", "calls"},
		{"screen", "Screen sharing", "calls"},
	},
	appearance: {
		{"displayNames", "Prefer display names over nicknames", ""},
		{"groupMembers", "Group members by online status", ""},
		{"themes", "Personal themes", ""},
		{"alerts", "Offer opt-in desktop alerts", ""},
		{"emoji", "Emoji picker", ""},
		{"search", "Search loaded messages", ""},
	},
}

func preset(name string) features {
	f := features{}
	for _, group := range switches {
		for _, item := range group {
			f[item.Key] = true
		}
	}
	var off []string
	switch name {
	case "Classic":
		off = []string{"guests", "standalone", "guestCreate", "guestModeration", "commands", "nicknameDMs", "guestDMs", "nickChanges", "extraNicks", "recovery", "inviteRegistration"}
	case "IRC":
		off = []string{"communities", "communityBar", "commons", "autoJoin", "friends", "groups", "dmFriends", "groupFriends", "displayNames", "groupMembers", "themes", "alerts", "inviteRegistration"}
	case "Mixed":
		off = []string{"dmFriends", "groupFriends", "inviteRegistration"}
	}
	for _, k := range off {
		f[k] = false
	}
	return f
}

// Settings saved before a switch existed gain it switched on, matching the
// Stoat feature baseline. Unknown switches still fail validation.
func addNewSwitches(f features) features {
	if f == nil {
		return f
	}
	for k := range preset("Classic") {
		if _, ok := f[k]; !ok {
			f[k] = k != "inviteRegistration"
		}
	}
	return f
}

func validateFlags(f features) error {
	all := preset("Classic")
	if len(f) != len(all) {
		return invalid("Reload to review all current switches.")
	}
	for k := range all {
		if _, ok := f[k]; !ok {
			return invalid("Unknown or missing switch. Reload settings.")
		}
	}
	if !f["standalone"] {
		if f["guests"] {
			return invalid("Enable top-level channels for guests or turn guest entry off.")
		}
		if !f["communities"] || !(f["createCommunity"] || f["joinCommunity"] || (f["commons"] && f["autoJoin"])) {
			return invalid("Keep a way to enter chat: top-level channels, Commons enrollment, Community creation or invitations.")
		}
	}
	return nil
}

type change struct {
	When   time.Time `json:"when"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
}

func record(history []change, actor, action string) []change {
	return append([]change{{time.Now().UTC(), actor, action}}, history[:min(len(history), 99)]...)
}

func (s *server) announce() {
	s.version = rand.Text()
	if s.changed != nil {
		close(s.changed)
	}
	s.changed = make(chan struct{})
}

func (q *request) sections() []string {
	if q.control.admin(q.key) {
		return sections
	}
	return q.control.Grants[q.key]
}

func (q *request) may(section string) bool {
	return slices.Contains(q.sections(), section)
}

func (q *request) current(version string) error {
	if q.moving {
		return busyStore
	}
	if version != q.version {
		return problem{409, "Settings changed since you opened them. Reload and review again."}
	}
	return nil
}

func (q *request) options() (any, error) {
	return map[string]any{"setup": !q.control.Ready, "preset": q.initialPreset(), "guests": q.flags["guests"],
		"registration": q.flags["registration"], "inviteRegistration": q.flags["inviteRegistration"],
		"recovery": q.flags["recovery"], "version": q.version}, nil
}

func (q *request) settings() (any, error) {
	if len(q.sections()) == 0 {
		return nil, forbidden
	}
	visible := map[string][]feature{}
	starts := map[string]features{}
	for _, name := range []string{"Classic", "IRC", "Mixed"} {
		f := preset(name)
		for section, items := range switches {
			if q.may(section) {
				visible[section] = items
			} else {
				for _, item := range items {
					delete(f, item.Key)
				}
			}
		}
		starts[name] = f
	}
	result := map[string]any{"version": q.version, "sections": q.sections(), "switches": visible, "flags": q.flags,
		"presets": starts, "admin": q.control.admin(q.key)}
	if q.may(accounts) {
		invites, err := q.list(`SELECT code,created,expires,used_by IS NOT NULL AS used FROM account_invites
			WHERE expires>datetime('now','subsec') ORDER BY created DESC LIMIT 100`)
		if err != nil {
			return nil, err
		}
		result["invites"] = invites
	}
	if q.control.admin(q.key) {
		list, err := q.list("SELECT account_key,primary_nickname FROM users WHERE password IS NOT NULL ORDER BY primary_nickname")
		if err != nil {
			return nil, err
		}
		var grants []map[string]any
		for _, account := range list {
			key := account["account_key"].(string)
			if access := q.control.Grants[key]; len(access) > 0 || q.control.admin(key) {
				grants = append(grants, map[string]any{"name": account["primary_nickname"], "sections": access, "admin": q.control.admin(key)})
			}
		}
		history := append(slices.Clone(q.history), q.control.Audit...)
		sort.SliceStable(history, func(i, j int) bool { return history[i].When.After(history[j].When) })
		result["grants"], result["audit"] = grants, history
	}
	if q.may(cacheSection) || q.may(exportSection) || q.may(backupSection) {
		status, err := q.storageStatus()
		if err != nil {
			return nil, err
		}
		result["storage"] = status
	}
	return result, nil
}

func (q *request) actor() (string, error) {
	var name string
	err := q.db.QueryRowContext(q, "SELECT primary_nickname FROM users WHERE account_key=?1", q.key).Scan(&name)
	return name, err
}

func (q *request) grants() (any, error) {
	if !q.control.admin(q.key) {
		return nil, forbidden
	}
	var input struct {
		Version, Nickname string
		Sections          []string
		Reviewed          bool
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if err := q.current(input.Version); err != nil {
		return nil, err
	}
	key, _, err := registeredAccount(q, q.db, input.Nickname)
	if err != nil {
		return nil, err
	}
	if q.control.admin(key) || q.control.Disabled[key] || !input.Reviewed {
		return nil, invalid("Only the Operator changes ChaiM Admin appointments. Review access for an enabled registered account.")
	}
	selected := []string{}
	for _, name := range input.Sections {
		if !slices.Contains(sections, name) || slices.Contains(selected, name) {
			return nil, invalid("Choose each valid section only once.")
		}
		selected = append(selected, name)
	}
	actor, err := q.actor()
	if err != nil {
		return nil, err
	}
	next := q.control.clone()
	delete(next.Grants, key)
	if len(selected) > 0 {
		next.Grants[key] = selected
	}
	next.Audit = record(next.Audit, actor, "Section access for "+input.Nickname+": ["+strings.Join(selected, ", ")+"]")
	return true, q.saveControl(next)
}

func (q *request) saveSettings() (any, error) {
	var input struct {
		Version   string
		Changes   features
		Reviewed  bool
		EndGuests bool
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if err := q.current(input.Version); err != nil {
		return nil, err
	}
	if !input.Reviewed || len(input.Changes) == 0 {
		return nil, invalid("Review your changes before applying them.")
	}
	next := maps.Clone(q.flags)
	var changed []string
	for section, items := range switches {
		for _, item := range items {
			if value, ok := input.Changes[item.Key]; ok {
				if !q.may(section) {
					return nil, forbidden
				}
				next[item.Key] = value
				delete(input.Changes, item.Key)
				if !slices.Contains(changed, section) {
					changed = append(changed, section)
				}
			}
		}
	}
	if len(input.Changes) != 0 {
		return nil, invalid("Unknown setting.")
	}
	if err := validateFlags(next); err != nil {
		return nil, err
	}
	endGuests := q.flags["guests"] && !next["guests"]
	if endGuests && !input.EndGuests {
		return nil, invalid("Confirm that all guests will be signed out immediately, including from calls.")
	}
	actor, err := q.actor()
	if err != nil {
		return nil, err
	}
	sort.Strings(changed)
	history := record(q.history, actor, strings.Join(changed, ", "))
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = validateAdmins(q, tx, q.control); err != nil {
		return nil, err
	}
	if endGuests {
		if _, err = tx.ExecContext(q, "DELETE FROM nickname_claims WHERE user_id IN (SELECT user_id FROM sessions WHERE guest)"); err != nil {
			return nil, err
		}
		if _, err = tx.ExecContext(q, "DELETE FROM sessions WHERE guest"); err != nil {
			return nil, err
		}
	}
	if !autoEnroll(q.flags) && autoEnroll(next) {
		if err = enroll(q, tx, 0); err != nil {
			return nil, err
		}
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	audit, err := json.Marshal(history)
	if err != nil {
		return nil, err
	}
	if err = requireChange(tx.ExecContext(q, "UPDATE app_meta SET options=?1,audit=?2", string(raw), string(audit))); err != nil {
		return nil, err
	}
	if err = q.applyCallPolicy(tx, next, endGuests); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	q.flags, q.history = next, history
	q.announce()
	return true, nil
}

var routeFeatures = map[string][]string{
	"POST /api/guest":                     {"guests"},
	"POST /api/register":                  {"registration"},
	"POST /api/nick":                      {"nickChanges"},
	"POST /api/recover":                   {"recovery"},
	"POST /api/join":                      {"standalone"},
	"POST /api/part":                      {"standalone"},
	"GET /api/directory":                  {"standalone", "listings"},
	"POST /api/channels/{id}/register":    {"standalone", "registerChannels"},
	"POST /api/channels/{id}/settings":    {"standalone"},
	"POST /api/channels/{id}/role":        {"standalone"},
	"POST /api/channels/{id}/call":        {"calls"},
	"POST /api/messages/{id}/react":       {"reactions"},
	"POST /api/messages/{id}/pin":         {"pins"},
	"POST /api/msg":                       {"commands", "direct", "nicknameDMs"},
	"POST /api/private":                   {"direct"},
	"POST /api/communities":               {"communities", "createCommunity"},
	"POST /api/communities/join":          {"communities", "joinCommunity"},
	"POST /api/communities/{id}/join":     {"communities", "joinCommunity"},
	"PATCH /api/communities/{id}":         {"communities"},
	"POST /api/communities/{id}/invite":   {"communities", "replaceInvite"},
	"POST /api/communities/{id}/channels": {"communities", "communityChannels"},
	"POST /api/communities/{id}/role":     {"communities"},
	"POST /api/friends":                   {"friends"},
	"POST /api/groups":                    {"groups"},
}

func (q *request) authorizeRoute() error {
	for _, key := range routeFeatures[q.r.Pattern] {
		if !q.flags[key] {
			return problem{403, "This feature is turned off in Global Settings."}
		}
	}
	if q.guestSession && (strings.HasPrefix(q.r.Pattern, "POST /api/communities") || q.r.Pattern == "POST /api/friends" || q.r.Pattern == "POST /api/groups") {
		return forbidden
	}
	return nil
}
