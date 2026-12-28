# ChaiM

Self-hosted chat with a choice of account-based Communities, IRC-style guest
channels, or both. Built with React, Next.js, TypeScript and Go.

**[Open ChaiM locally](http://127.0.0.1:3210)** |
[Testing instructions](TESTING_INSTRUCTIONS.md) |
[Project map](PROJECT_MAP.md) |
[Numbered screen map](COMPONENT_MAP.md) |
[Feature baseline](FEATURE_BASELINE.md)

## What ChaiM is

Use **Global Settings** above your profile to choose a starting point, edit
individual switches and review how they will affect everyone. **My Settings**
is separate: it controls your own profile, theme and notification choices.

| Preset | What people see |
| --- | --- |
| **Classic** (new installations) | Sign in or create an account. Start in ChaiM Commons with `#general`, `#introductions` and `#ideas`. Join Communities, make friends, message friends and create private groups. |
| **IRC** | Enter as a guest or identify a registered nickname. Join top-level channels, use commands and message nicknames. Communities, Friends and groups are hidden. |
| **Mixed** | Guest channels alongside Communities and social tools for registered accounts. Private messages and group invitations need not be friends-only. |

Presets are editable, not permanent modes. Hiding a conversation type doesn't
publish or erase it. Normal session, queue and channel-history rules still
apply. Turning off guests signs them out and ends their calls immediately.

ChaiM's original repository fork came from the
[Stoat self-hosted project](https://github.com/stoatchat/self-hosted). The old
deployment files remain in the repository as historical material. The current
ChaiM app is an independent implementation; it does not need a Stoat service or
account. The previous `main` branch history is preserved on the `origin` branch.

## What can be configured

- Guest entry, registration, nickname protection, recovery and changes.
- Community navigation, Commons enrollment, invitations, persistent channels,
  moderator roles, bans and restoration.
- Standalone channels, joining to create, temporary guest roles, registration,
  history retention, staff listings and slash commands.
- Friends and requests, direct messages, offline delivery, private groups
  and separate friends-only rules for messages and invitations.
- Replies, `@nickname` mention highlights and counts, text formatting and
  links, and pinned messages.
- Home with Saved Notes, persistent presence/custom status and personal
  settings destinations. A PWA shell and self-hosted Community discovery are
  also available.
- File and GIF uploads, reactions, calls, camera, screen sharing, names,
  member grouping, themes, desktop alerts, emoji and loaded-message search.

Stoat features that ChaiM must keep, and those still missing, are listed in the
[feature baseline](FEATURE_BASELINE.md).

ChaiM Admins can delegate individual sections to registered accounts. Staff,
Community and channel roles do not automatically grant Global Settings access.
Only the host Operator appoints or retires Admins. A verified replacement is
required before the last working Admin can step down.

## Technology

| Area | Technology |
| --- | --- |
| Interface | React 19 and TypeScript |
| Frontend framework | Next.js 16 (static export) |
| Backend and API | Go 1.26 |
| Main database | Local SQLite by default, or a prepared PostgreSQL database |
| Live updates | Redis and WebSockets |
| Voice and video | LiveKit |
| Local application services | Docker Compose |

Next.js builds static pages. The Go application serves those pages and the API
from one address. Only Go connects to the database. **Supabase is optional.**

## Getting started

On a new installation, no database credentials or `.env` file are needed.
Use Docker Desktop with Linux containers. From the repository root in
PowerShell, start ChaiM and authorize the first-run wizard:

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
docker compose -f infrastructure\compose.yml up -d --build --wait
docker compose -f infrastructure\compose.yml exec app /chaim authorize
```

Keep the one-use code private. Within ten minutes, open
[local ChaiM](http://127.0.0.1:3210), enter the code, create the first
**ChaiM Admin** and review the defaults. This account owns ChaiM Commons.
An existing IRC SQLite store keeps IRC defaults at setup. Later starts
load saved choices; do not repeat authorization.

Stop ChaiM without deleting data:

```powershell
docker compose -f infrastructure\compose.yml stop
```

Always pass `-f infrastructure\compose.yml`. The root `compose.yml` is the
legacy Stoat deployment, not ChaiM. The old local data volume is preserved but
is not connected to the new ChaiM database.

## Storage choices

- **SQLite primary:** chat stays writable locally during an export outage.
  Optionally copy changes, including deletions, to a new protected PostgreSQL
  destination. Conflicting remote changes stop export. A mirror is not a backup.
- **PostgreSQL primary:** choose a named connection prepared by the Operator.
  Optional SQLite caches for the public directory and recent messages check
  permissions and freshness with PostgreSQL. During an outage writes pause
  and ordinary text drafts stay in the tab. No second history is created.
- **Backups:** take a private snapshot on demand. An Admin can move or restore
  to a separate store after reauthentication and verification. ChaiM keeps the
  previous store. Protect the `local-chat` volume even when SQLite is off:
  installation authority and backups live there.

See the [setup and recovery guide](TESTING_INSTRUCTIONS.md) before connecting
any database. Never apply the initial schema to an active or historical store.
A PostgreSQL database prepared for an earlier ChaiM version needs an
administrator to apply [upgrade.sql](backend/upgrade.sql) once. Until then
ChaiM refuses to use it as the primary, and export to it keeps retrying with
that instruction shown in Storage. Local SQLite upgrades itself.
The isolated tests use local PostgreSQL, not a hosted provider.

## Project structure

```text
ChaiM
|-- frontend/        React, Next.js, components and browser tests
|-- backend/         Go API, administration, SQLite and PostgreSQL storage
|-- infrastructure/  ChaiM Docker and LiveKit configuration
|-- .env.example     Optional database profiles; real settings only in ignored .env
|-- PROJECT_MAP.md   Plain-English architecture map
|-- COMPONENT_MAP.md Numbered interface map
`-- TESTING_INSTRUCTIONS.md
```

## Known limits

This is a local development version, not a production-ready public service.
Several Stoat features are still missing, including profile pictures, custom
status, blocking and kicking; see the [feature baseline](FEATURE_BASELINE.md).
Online GIF search, custom emoji, full-history search, robust abuse prevention,
public HTTPS hosting, off-host disaster recovery, formal security review and
remote-network call verification still need work. Open guest access should not be exposed to
the public internet until the deployment has appropriate protections.

## Development checks

```powershell
npm.cmd --prefix frontend run typecheck
npm.cmd --prefix frontend run build
```

Use the [isolated testing instructions](TESTING_INSTRUCTIONS.md#isolated-automated-testing)
for storage and browser tests. These create accounts and messages; never run
them against personal databases or a Supabase project.

## Focused changes

Use [COMPONENT_MAP.md](COMPONENT_MAP.md) to name one screen area and
[PROJECT_MAP.md](PROJECT_MAP.md) to locate its behavior. Describe what should
change and what must stay the same; review and approve the affected-file plan
before editing.

## License

See [LICENSE](LICENSE).
