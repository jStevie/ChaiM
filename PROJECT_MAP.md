# ChaiM project map

**Start here:** [Open ChaiM](http://127.0.0.1:3210) |
[Testing instructions](TESTING_INSTRUCTIONS.md) |
[Numbered screen map](COMPONENT_MAP.md) |
[Feature baseline](FEATURE_BASELINE.md)

ChaiM can run as account-based Communities, IRC-style guest channels or a
mix. A Community is what earlier versions called a server. The same Go
service, database and React interface handle all three presets. Settings
control what is available; presets do not create separate installations.

The old root [Compose file](compose.yml) and deployment files are retained from
the original Stoat fork. They are not used to start ChaiM. Use
[ChaiM Compose](infrastructure/compose.yml).

## Where a change belongs

| What you want to change | Where to look first | What to keep separate |
| --- | --- | --- |
| What a button or screen looks like | [Screen map](COMPONENT_MAP.md) and [React components](frontend/src/components) | Server-side rules |
| First-run setup, Operator commands, appointments, recovery and last-Admin protection | [Installation authority](backend/admin.go), [server startup](backend/main.go) and [setup wizard](frontend/src/components/Setup.tsx) | Chat backups and public registration |
| Global Settings, presets, section grants and live changes | [Feature rules](backend/settings.go), [request handling](backend/main.go) and [Global Settings](frontend/src/components/GlobalSettings.tsx) | [Personal preferences](frontend/src/components/Preferences.tsx) |
| Guest sessions, registration, identification, nickname recovery | [Accounts](backend/accounts.go) | Channel roles |
| Commons, Community membership, invitations, bans and restoration | [Communities](backend/communities.go) and [Community controls](frontend/src/components/Communities.tsx) | Joining a top-level channel by name |
| Friends, requests, named groups and private conversations | [Social rules](backend/social.go), [private chat](backend/spaces.go) and [Friends](frontend/src/components/Friends.tsx) | Public directory and Community membership |
| Joining, parting, registering and moderating top-level channels | [Channel behavior](backend/spaces.go) | Community and installation permissions |
| Sending, replying, mentioning, pinning, editing, deleting, reading and reacting | [Messages](backend/messages.go) and [snapshot](backend/state.go) | How messages look in 04, including [formatting](frontend/src/components/Formatted.tsx) |
| Visible channels, effective roles, members, unread counts and history | [Snapshot](backend/state.go), [SQLite access view](backend/sqlite.sql), [PostgreSQL access view](backend/schema.sql) and [browser types](frontend/src/lib/chat.ts) | UI-only hiding is not authorization |
| Offline private-message queue, delivery and expiry | [Message handling](backend/messages.go), [snapshot](backend/state.go) and [cleanup](backend/cleanup.go) | Nickname claims |
| Upload limits and downloads | [Files](backend/files.go) | Attachment button in 05A |
| Call access, signal proxy and active camera/screen permissions | [Go call service](backend/calls.go), [LiveKit](infrastructure/calls.yaml) and [call panel](frontend/src/components/CallPanel.tsx) | The separate [test media ports](infrastructure/calls.test.yaml) |
| Presence, updates, reconnection and drafts | [Live updates](backend/live.go), [browser updates](frontend/src/hooks/useChat.ts) and [composer](frontend/src/components/MessageComposer.tsx) | Persistent message records |
| Main database and named connection profiles | [Shared storage](backend/storage.go), [PostgreSQL adapter](backend/postgres.go), [Compose](infrastructure/compose.yml) and [blank profile template](.env.example) | Historical database volumes and private credentials |
| Upgrading a PostgreSQL database prepared for an earlier version | [Administrator upgrade](backend/upgrade.sql), [startup check](backend/postgres.go) and [automatic SQLite upgrade](backend/storage.go) | The initial [schema](backend/schema.sql), which is only for new, empty databases |
| Optional one-way export | [Export worker](backend/sync.go), [export safeguards](backend/sync.sql) and [setup guide](TESTING_INSTRUCTIONS.md) | Switching the primary or taking a backup |
| Public directory and recent-message caches | [SQLite read cache](backend/cache.go) and [PostgreSQL revisions](backend/schema.sql) | Local writable history and Redis presence |
| Protected backups, moves and restores | [Storage operations](backend/backup.go) and [installation control](backend/admin.go) | Admin appointments and grants never come from the snapshot |
| Isolated checks | [Test Compose override](infrastructure/compose.test.yml), [IRC tests](frontend/tests/chat.spec.ts) and [settings tests](frontend/tests/settings.spec.ts) | Never point tests at a personal or hosted database |

## Who controls what?

The **ChaiM Operator** uses a private host socket to authorize setup, appoint
Admins and recover access. The **ChaiM Admin** manages installation features,
section grants, the main database and restore. A **Section Manager** gets
only named sections. **ChaiM Staff** retain channel listing and moderation
duties. Community and channel owners and moderators have local powers only.
Appointments use permanent account keys, not changeable nicknames.

When someone saves a reviewed change in **12 Global Settings**, Go checks
their sections and the revision. A stale form cannot replace newer settings.
Feature switches are saved in the active chat database. The private control
file in the `local-chat` volume holds installation authority and the selected
store separately. Live connections recheck their sessions; each client loads
its own permitted snapshot. Signed-out screens refresh their entry choices.

## What happens when I send a channel message?

1. **05 Message Composer** sends text from React using the
   [browser request helper](frontend/src/lib/chat.ts). Next.js builds the
   [page](frontend/src/app/page.tsx); [Go](backend/main.go) serves it and
   handles requests at the same origin.
2. Go checks the session, current feature rules and membership. The two
   schemas use matching `access` views for history, files and notifications.
   `can_send` also gates posting, edits, deletions, reactions and calls. A
   friends-only DM can remain readable without allowing new interaction.
3. Go writes to **one** primary: local SQLite or the selected PostgreSQL
   profile. PostgreSQL outages pause sending rather than fork the history.
   The optional read cache cannot authorize an offline read.
4. Redis signals connected channel members. Their browsers get a WebSocket
   update and fetch their own permitted data.
5. If offline delivery is enabled, a message to an offline account is queued for
   up to 24 hours; one for a guest is queued for up to two minutes. Messages
   received by the account are no longer in the queue.

With SQLite primary and export enabled, the [export worker](backend/sync.go)
copies local records to a fresh PostgreSQL destination, then sends changes,
including deletions. It retries after outages without blocking local chat.
It stops on a different source or an independent edit. There is no reverse
sync. A move or restore verifies a separate target before changing the
selected store, keeps the previous store and turns export and caches off.

Only Go connects to PostgreSQL, using the restricted `chaim_app` login. An
administrator prepares the destination separately. The login cannot change
the schema or assign staff status. It can still access private chat data;
never use a Supabase service-role key.

## Channel and identity rules

- Guest entry is optional. Sign-in remains available when registration is off.
- Names are temporarily claimed by an active session. Registered nicknames can
  be recovered by their account; other users can use the name while free unless
  its owner enables **Require identification**.
- Guest sessions expire after two minutes without activity. That is also the
  reconnect grace period for transient channels and temporary guest moderator
  privileges.
- Joining a new top-level channel can create it if enabled. An unregistered
  channel is removed when its last member leaves.
- A registered user who owns a channel can register it. The channel's settings
  remain when empty. History retention is optional and disabled by default.
- Listed-channel visibility is off by default and can only be toggled by staff.
- Community channels persist and inherit Community membership. A top-level
  channel of the same name is unrelated. Hiding Communities doesn't lift bans.
- Direct conversations have two participants. Named private groups have
  explicit membership. Disabling Friends doesn't waive friends-only rules.
  No private chat appears in the public channel directory.

## How to stay in control

1. **Identify.** Describe one change and what should stay the same. A cropped
   screenshot with private details hidden is enough if you don't know the name.
2. **Review.** Ask for the target, files, possible side effects and a way to
   check the result. Correct the target before approving edits.
3. **Approve just that plan.** For example: "Approved for the channel list
   appearance only. Don't change channel access or restart anything."
4. **Check.** In VS Code, open **Source Control** (`Ctrl+Shift+G`). Compare
   changed files with the approved list. Ask about any extra files before
   keeping the changes.
5. **Save a good version.** A Git commit is a save point for tracked files, not
   a backup of SQLite, Supabase records, Docker volumes or private credentials.

The [Copilot instructions](.github/copilot-instructions.md) describe this
workflow for the assistant. They guide its behavior but don't lock files.
