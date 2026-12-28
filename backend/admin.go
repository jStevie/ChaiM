package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// This file is not part of a chat backup. All authorities are bound to
// permanent account keys; nicknames are only used to look up registered owners.
type installation struct {
	ID, StoreID, Primary, SQLitePath string
	Ready, Existing, SQLite          bool
	Admins                           map[string]bool // A new appointment must demonstrate sign-in before a handoff.
	Disabled, Staff                  map[string]bool
	Grants                           map[string][]string
	DirectoryCache, MessageCache     bool
	Export                           string
	Audit                            []change
}

func (c installation) clone() installation {
	c.Admins = maps.Clone(c.Admins)
	c.Disabled = maps.Clone(c.Disabled)
	c.Grants = maps.Clone(c.Grants)
	c.Staff = maps.Clone(c.Staff)
	return c
}

func (c installation) admin(key string) bool {
	_, appointed := c.Admins[key]
	return appointed && !c.Disabled[key]
}

func (s *server) saveControl(next installation) error {
	dir := filepath.Join(s.root, "control")
	f, err := os.CreateTemp(dir, ".control-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(next); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(dir, "installation.json")); err != nil {
		return err
	}
	s.control = next
	s.announce()
	return nil
}

func (s *server) initialize(ctx context.Context, root string) error {
	s.root = root
	dir := filepath.Join(root, "control")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	s.announce()
	raw, err := os.ReadFile(filepath.Join(dir, "installation.json"))
	fresh := errors.Is(err, os.ErrNotExist)
	if fresh {
		if _, err = os.Stat(filepath.Join(root, "initialized")); !errors.Is(err, os.ErrNotExist) {
			return errors.New("installation controls missing; restore the private control file, not public setup")
		}
		_, err = os.Stat(filepath.Join(root, "chaim.sqlite"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		s.control = installation{ID: rand.Text(), Primary: localPrimary, SQLite: true, SQLitePath: "chaim.sqlite",
			Existing: err == nil, Admins: map[string]bool{}, Disabled: map[string]bool{}, Staff: map[string]bool{}, Grants: map[string][]string{}}
		if configured(defaultExport) {
			s.control.Export = defaultExport
		}
	} else if err != nil {
		return err
	} else if json.Unmarshal(raw, &s.control) != nil || s.control.ID == "" || s.control.StoreID == "" || s.control.Admins == nil ||
		s.control.Disabled == nil || s.control.Grants == nil || s.control.Staff == nil {
		return errors.New("invalid installation controls; restore the private control file")
	}
	c := s.control
	if c.Primary == localPrimary {
		path := filepath.Join(root, c.SQLitePath)
		if !fresh {
			if _, err := os.Stat(path); err != nil {
				return errors.New("the selected SQLite store is missing; refusing to start a new history")
			}
		}
		db, err := openStore(path)
		if err != nil {
			return err
		}
		s.db = &store{DB: db}
	} else {
		s.db, err = openPostgres(ctx, c.Primary)
		if err != nil {
			return err
		}
	}
	var id, owner, options, audit string
	if err = s.db.QueryRowContext(ctx, `SELECT store_id,installation,options,audit FROM app_meta`).
		Scan(&id, &owner, &options, &audit); err != nil {
		return err
	}
	if fresh && owner == "" {
		c.StoreID = id
		if err = s.saveControl(c); err != nil {
			return err
		}
	}
	if c.StoreID != id || (owner != "" && owner != c.ID) || (c.Ready && owner == "") {
		return errors.New("wrong chat database; check the selected profile and installation controls")
	}
	if owner == "" {
		s.flags = preset(s.initialPreset())
		return nil
	}
	if json.Unmarshal([]byte(options), &s.flags) != nil || json.Unmarshal([]byte(audit), &s.history) != nil || validateFlags(addNewSwitches(s.flags)) != nil {
		return errors.New("invalid saved chat settings")
	}
	if err = validateAdmins(ctx, s.db, c); err != nil {
		return err
	}
	// Complete a setup interrupted between committing the account and closing the wizard.
	if !c.Ready {
		c.Ready = true
		return s.saveControl(c)
	}
	return nil
}

func (s *server) initialPreset() string {
	if s.control.Existing {
		return "IRC"
	}
	return "Classic"
}

func adminLogin(ctx context.Context, db rowQuery, key string) (int64, []byte, error) {
	var user int64
	var password []byte
	var nick string
	err := db.QueryRowContext(ctx, `SELECT u.id,u.password,n.nickname FROM users u
		JOIN registered_nicknames n ON u.id=n.user_id AND n.nickname=u.primary_nickname
		WHERE u.account_key=?1 AND u.password IS NOT NULL`, key).Scan(&user, &password, &nick)
	if err != nil {
		return 0, nil, err
	}
	if _, err = bcrypt.Cost(password); err != nil || !username.MatchString(nick) {
		return 0, nil, invalid("The ChaiM Admin cannot sign in.")
	}
	return user, password, nil
}

func validateAdmins(ctx context.Context, db rowQuery, c installation) error {
	for key, verified := range c.Admins {
		if verified && !c.Disabled[key] {
			if _, _, err := adminLogin(ctx, db, key); err == nil {
				return nil
			} else if !errors.Is(err, sql.ErrNoRows) {
				var p problem
				if !errors.As(err, &p) {
					return err
				}
			}
		}
	}
	return invalid("Keep at least one working ChaiM Admin. Appoint a replacement and have them sign in first.")
}

func (q *request) setup() (any, error) {
	if q.control.Ready {
		return nil, forbidden
	}
	if err := q.limitAuth(); err != nil {
		return nil, err
	}
	var input struct {
		credentials
		Code     string
		Reviewed bool
	}
	if err := q.decode(&input); err != nil {
		return nil, err
	}
	if !input.Reviewed || !time.Now().Before(q.setupUntil) || subtle.ConstantTimeCompare(q.setupDigest, digest(input.Code)) != 1 {
		return nil, invalid("Review the defaults and enter a current one-use code from the ChaiM Operator.")
	}
	if err := q.finishSetup(input.credentials, nil); err != nil {
		return nil, err
	}
	q.restartExport()
	return true, q.startSession(false)
}

func (s *server) setupTestAccounts(ctx context.Context) error {
	if s.control.Ready || s.control.Existing || s.db.pg {
		return errors.New("refusing to add test accounts to an existing installation")
	}
	q := &request{server: s, Context: ctx}
	admin := credentials{Username: "test_admin", Password: os.Getenv("CHAIM_CHECK_ADMIN_PASSWORD")}
	member := credentials{Username: "test_user", Password: os.Getenv("CHAIM_CHECK_USER_PASSWORD")}
	return q.finishSetup(admin, &member)
}

func setupPassword(input credentials) (string, []byte, error) {
	c, err := validatedCredentials(input)
	if err != nil {
		return "", nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	return c.Username, hash, err
}

func (q *request) finishSetup(admin credentials, member *credentials) error {
	nick, hash, err := setupPassword(admin)
	if err != nil {
		return err
	}
	tx, err := q.db.BeginTx(q, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	next := q.control.clone()
	key := rand.Text()
	next.Admins = map[string]bool{key: true}
	if err = q.createAccount(tx, nick, hash, key); err != nil {
		return err
	}
	if _, err = q.createCommunity(tx, "ChaiM Commons", true); err != nil {
		return err
	}
	if member != nil {
		name, password, err := setupPassword(*member)
		if err != nil {
			return err
		}
		user := &request{server: q.server, Context: q.Context}
		if err = user.createAccount(tx, name, password, rand.Text()); err != nil {
			return err
		}
	}
	if err = validateAdmins(q, tx, next); err != nil {
		return err
	}
	options, err := json.Marshal(q.flags)
	if err != nil {
		return err
	}
	if err = requireChange(tx.ExecContext(q, "UPDATE app_meta SET installation=?1,options=?2 WHERE installation=''", next.ID, string(options))); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(q.root, "initialized"), []byte(next.ID), 0600); err != nil {
		return err
	}
	if err = q.saveControl(next); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	q.setupDigest = nil
	next.Ready = true
	next.Audit = record(next.Audit, nick, "First ChaiM Admin and Commons owner")
	return q.saveControl(next)
}

func registeredAccount(ctx context.Context, db rowQuery, name string) (string, int64, error) {
	nick, err := validateNick(name)
	if err != nil {
		return "", 0, err
	}
	var key string
	var id int64
	err = db.QueryRowContext(ctx, `SELECT u.account_key,u.id FROM users u JOIN registered_nicknames n ON n.user_id=u.id
		WHERE n.nickname=?1 AND u.password IS NOT NULL`, nick).Scan(&key, &id)
	if errors.Is(err, sql.ErrNoRows) {
		err = invalid("Choose a registered account, not a temporary nickname.")
	}
	return key, id, err
}

// Only the private Unix socket serves these commands. They are never HTTP routes.
func (s *server) operator(ctx context.Context, args []string) (string, error) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.db == nil {
		return "", reconnecting
	}
	if len(args) == 1 && args[0] == "authorize" && !s.control.Ready {
		code := rand.Text()
		s.setupDigest = digest(code)
		s.setupUntil = time.Now().Add(10 * time.Minute)
		return code, nil
	}
	if !s.control.Ready || len(args) < 2 || len(args) > 3 {
		return "", invalid("Use authorize before setup. After setup use appoint, retire, disable, enable, staff, unstaff or recover with a registered nickname.")
	}
	if s.moving {
		return "", busyStore
	}
	next := s.control.clone()
	key, id, err := registeredAccount(ctx, s.db, args[1])
	if err != nil {
		return "", err
	}
	result := "Saved."
	switch args[0] {
	case "appoint":
		if next.Disabled[key] || next.admin(key) {
			return "", invalid("Choose an enabled account that is not already a ChaiM Admin.")
		}
		if _, _, err = adminLogin(ctx, s.db, key); err != nil {
			return "", err
		}
		next.Admins[key] = false
		delete(next.Grants, key)
		result = "Appointed. Have this Admin sign in again before retiring another Admin."
	case "retire", "disable":
		_, appointed := next.Admins[key]
		if args[0] == "retire" && !appointed {
			return "", invalid("That account is not a ChaiM Admin.")
		}
		if args[0] == "retire" {
			delete(next.Admins, key)
		} else {
			next.Disabled[key] = true
			if appointed {
				next.Admins[key] = false
			}
		}
		if err = validateAdmins(ctx, s.db, next); err != nil {
			return "", err
		}
		var owns bool
		if err = s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM community_members m JOIN communities c
			ON c.id=m.community_id WHERE c.commons AND m.user_id=?1 AND m.role='owner')`, id).Scan(&owns); err != nil {
			return "", err
		}
		if owns {
			if len(args) != 3 {
				return "", invalid("Name the verified ChaiM Admin taking ownership of Commons as the last argument.")
			}
			replacement, to, err := registeredAccount(ctx, s.db, args[2])
			if err != nil {
				return "", err
			}
			if replacement == key || !next.Admins[replacement] || next.Disabled[replacement] {
				return "", invalid("The replacement must be another verified ChaiM Admin.")
			}
			if _, _, err = adminLogin(ctx, s.db, replacement); err != nil {
				return "", err
			}
			if err = s.handoffCommons(ctx, id, to); err != nil {
				return "", err
			}
		}
		if args[0] == "disable" {
			if err = s.endCallsFor(ctx, id); err != nil {
				return "", err
			}
			if _, err = s.db.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?1", id); err != nil {
				return "", err
			}
		}
	case "enable":
		delete(next.Disabled, key)
	case "staff", "unstaff":
		next.Staff[key] = args[0] == "staff"
	case "recover":
		if _, ok := next.Admins[key]; !ok {
			return "", invalid("Recovery is for an appointed ChaiM Admin only.")
		}
		result = rand.Text()
		password, err := bcrypt.GenerateFromPassword([]byte(result), bcrypt.DefaultCost)
		if err != nil {
			return "", err
		}
		if err = s.endCallsFor(ctx, id); err != nil {
			return "", err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return "", err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id=?1", id); err != nil {
			return "", err
		}
		if err = requireChange(tx.ExecContext(ctx, "UPDATE users SET password=?1 WHERE id=?2", password, id)); err != nil {
			return "", err
		}
		if err = tx.Commit(); err != nil {
			return "", err
		}
		delete(next.Disabled, key)
	default:
		return "", invalid("Unknown Operator command.")
	}
	if err = validateAdmins(ctx, s.db, next); err != nil {
		return "", err
	}
	next.Audit = record(next.Audit, "ChaiM Operator", args[0]+" "+args[1])
	return result, s.saveControl(next)
}

const socketPath = "control/operator.sock"

type operatorReply struct {
	Result, Error string
}

func runOperator(args []string) error {
	conn, err := net.DialTimeout("unix", socketPath, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err = json.NewEncoder(conn).Encode(args); err != nil {
		return err
	}
	var reply operatorReply
	if err = json.NewDecoder(conn).Decode(&reply); err != nil {
		return err
	}
	if reply.Error != "" {
		return errors.New(reply.Error)
	}
	fmt.Println(reply.Result)
	return nil
}

func serveOperator(s *server, listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Print("Operator socket closed")
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		conn.SetDeadline(time.Now().Add(30 * time.Second))
		var args []string
		var reply operatorReply
		if err = json.NewDecoder(conn).Decode(&args); err == nil {
			reply.Result, err = s.operator(ctx, args)
		}
		if err != nil {
			reply.Result = ""
			reply.Error = "Operator action failed. Check the account and active database."
			var p problem
			if errors.As(err, &p) {
				reply.Error = p.message
			}
		}
		if err = json.NewEncoder(conn).Encode(reply); err != nil {
			log.Print("Could not deliver Operator reply")
		}
		conn.Close()
		cancel()
	}
}
