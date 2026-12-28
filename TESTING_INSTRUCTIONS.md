# ChaiM setup and testing

[Numbered screen map](COMPONENT_MAP.md) |
[Project map](PROJECT_MAP.md) |
[Open local ChaiM](http://127.0.0.1:3210)

**Supabase is optional.** A fresh installation needs no `.env` file. It
starts with one writable SQLite database, `/data/chaim.sqlite`, in the
`local-chat` volume. Redis handles live updates. A new volume starts empty:
ChaiM does not import accounts from a remote URL or attach historical volumes.

To try ChaiM without setting up your own installation, use [quick test mode](#quick-test-mode).
For the test suites, skip to [isolated automated testing](#isolated-automated-testing).
The following setup commands are for the installation you deliberately choose
to run. Keep one app instance per installation. Protect the entire `local-chat`
volume, including `/data/initialized`, `/data/control/installation.json` and
private backups, even if you later turn SQLite off.

## Start or stop the local app

Requirements: Windows PowerShell and Docker Desktop with Linux containers.
From the repository root:

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
docker compose -f infrastructure\compose.yml up -d --build --wait
```

For the first run only, the person controlling the Docker host (the **ChaiM
Operator**) issues a private, one-use setup code:

```powershell
docker compose -f infrastructure\compose.yml exec app /chaim authorize
```

Open [http://127.0.0.1:3210](http://127.0.0.1:3210). Enter the code in
**Create the first ChaiM Admin**, choose a new registered nickname and
password, review the starting settings and select **Finish setup**. The code
expires in ten minutes. Authorizing again before setup replaces it. Never
post the code or a password in chat. Public entry stays closed until setup
succeeds. The first Admin owns ChaiM Commons.

Fresh installations use **Classic**. An existing SQLite store from the
preceding IRC layout keeps its channels and starts the wizard with **IRC**.
Choose an unused Admin nickname. Saved settings survive restarts. A missing
control file after setup does not authorize a new wizard: restore the matching
private installation files instead of creating a new history.

Stop without deleting data:

```powershell
docker compose -f infrastructure\compose.yml stop
```

Always include `-f infrastructure\compose.yml`; the root Compose file starts
the legacy Stoat services. Do not delete Docker volumes. The prior local
database volume is preserved but is not connected to the new ChaiM app.

## Choose the chat experience

Open **Global Settings** above your profile (on mobile, open navigation).
Under **Features** pick a preset or expand individual sections. A preset only
fills in your editable switches. Choose **Review changes**, check the effects
and select **Apply changes**. There is no restart. Reload and review again
if another person saved newer settings. **Activity** shows recent changes
to Admins. **My Settings** beside your profile is personal, not global.

| Preset | Try it in a second browser window on a test installation |
| --- | --- |
| **Classic** | Create an account. Commons includes `#general`, `#introductions` and `#ideas`. Use **Communities** to create one or join by invitation. Send and accept a friend request, then start a private chat. |
| **IRC** | Enter a nickname, choose **Start chatting**, then **+** beside **Your channels**. Join `#general` by name, try `/help`, register your nickname and register a channel you own. This `#general` is separate from Commons. |
| **Mixed** | Join a top-level channel as a guest. Registered accounts can also use Communities, Friends, direct messages and named groups. |

- **Accounts:** guest access, registration, nickname changes, extra nicknames,
  protection and recovery. Turning guests off requires confirmation and ends
  their sessions and calls immediately. Existing account sign-in stays available.
- **Communities:** configure the bar and unread counts, creation, invitations,
  Commons, automatic enrollment, channel creation, roles, bans and restoration.
  Turning enrollment on also adds existing registered accounts without lifting
  bans. Community Owners and Moderators have authority in that Community only.
- **Channels & messages:** allow top-level channels, joining to create, guest
  creation or moderation, registration, history choices, staff listings,
  commands, uploads, GIFs, reactions, replies, `@nickname` mentions, text
  formatting and pinned messages independently. Unregistered channels
  disappear when empty. Registered owners can opt into retaining history.
  Guest moderator powers expire with the guest session. Settings saved by an
  earlier version gain newly added switches turned on.
  The account switch for invitation-only registration issues one-use codes
  from Global Settings; Home discovery lists Communities only when their
  owner enables it.
- **Social:** configure Friends, requests, direct messages, nickname and guest
  messaging, offline delivery and named groups of 2-9 other registered accounts.
  Friends-only rules for messages and group invitations are independent. With
  Friends off, those requirements still block new interactions unless explicitly
  relaxed. Losing a required friendship leaves private history readable but
  ends the call and blocks sending, edits, deletions and reactions.
- **Calls:** voice, camera and screen sharing are separate. Mic and camera
  start off. Changes affect permissions in existing calls, not only buttons.
- **Appearance:** display names, member grouping, themes, desktop alerts,
  emoji picker and search of loaded messages. Alerts still require personal
  consent. Hiding the picker or search doesn't block typed emoji or browser Find.

Turning off a conversation type hides it, including history and files, rather
than making it public or deleting it. Normal expiry still applies: inactive
guest sessions have a two-minute grace period. Undelivered private messages
expire after 24 hours for registered recipients or two minutes for guests.
Ordinary text drafts are kept in this browser tab for the same account and
conversation. Commands and file selections are not saved as drafts.

### Slash commands

When enabled, `/help` lists available commands. Identity commands open
password forms. Never type a password in the message box. Turning off commands
doesn't turn command text into a public message.

| Command | What it does |
| --- | --- |
| `/join #channel` | Join a channel or create it if new |
| `/part [#channel]` | Leave the selected channel or the named channel |
| `/nick nickname` | Change your current nickname |
| `/msg nickname message` | Send a private message, including to an offline registered user |
| `/identify` | Identify using a registered nickname and password |
| `/recover nickname` | Recover a nickname registered to you |
| `/register` | Register the nickname you are currently using |
| `/register-channel #channel` | Register a channel you own |
| `/history on` or `/history off` | Set history retention for your registered channel |
| `/list` | Browse registered channels that staff chose to list |
| `/help` | Show the command list |

## Delegate access and prevent lockout

In **Global Settings > Permissions**, a ChaiM Admin enters a registered
nickname, selects sections, confirms the replacement and chooses **Save section
access**. Clear all sections to revoke access. A **Section Manager** sees only
their controls and cannot delegate. A preset applies only to their sections.
The six chat sections above plus **Cache**, **Export** and **Backup** can each
be granted separately. Backup access allows creating snapshots and checking
status, not downloading or restoring them. Only Admins switch the primary,
disable SQLite or restore.

**ChaiM Staff** can list registered channels and help manage channel roles.
Staff, Community and channel roles give no automatic Global Settings access.
Host commands use a private socket, not the browser. Examples below are
separate actions; replace the sample names with registered nicknames:

```powershell
docker compose -f infrastructure\compose.yml exec app /chaim staff helper
docker compose -f infrastructure\compose.yml exec app /chaim unstaff helper
docker compose -f infrastructure\compose.yml exec app /chaim appoint new_admin
```

Have the new Admin **sign out and sign back in** and check Global Settings
before retiring another Admin. Only the Operator may remove an appointment,
disable an account or recover Admin access. When replacing the Commons owner,
include another verified Admin as the last argument to transfer ownership.
For other accounts omit the final argument.

```powershell
docker compose -f infrastructure\compose.yml exec app /chaim retire old_admin new_admin
docker compose -f infrastructure\compose.yml exec app /chaim disable account_name
docker compose -f infrastructure\compose.yml exec app /chaim enable account_name
docker compose -f infrastructure\compose.yml exec app /chaim recover admin_name
```

Retiring removes the appointment, not the account. Disabling signs the account
out. ChaiM rejects changes that would remove the last verified, enabled Admin
able to sign in. Recovery is for an appointed Admin: it ends sessions, enables
the account and prints a **new private password** to the Operator. Deliver it
privately. It does not reopen setup. Make a new backup after a handoff or
password recovery.

## Optional PostgreSQL connections

SQLite is the starting primary. **Global Settings > Storage** uses names,
never connection strings. With no profiles configured you can still back up
and restore to a new SQLite file. To add PostgreSQL:

1. Have a database administrator prepare a **new, empty, dedicated** database
   per destination. Never run the initial SQL against an active or historical
   database. Use PostgreSQL 15 or newer with support for the supplied views,
   row policies, functions and triggers. Local checks use PostgreSQL 17.
2. Create the restricted login if it doesn't already exist on that cluster:

   ```sql
   CREATE ROLE chaim_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE
       NOREPLICATION NOBYPASSRLS;
   ```

   Set a strong private password using the administrator's password tool
   (for example `\password chaim_app` in `psql`). The role must not own the
   schema or tables, have `CREATE` on `public`, or be able to assign staff.
3. As the **administrator**, apply [schema.sql](backend/schema.sql) once
   in that database, for example via Supabase SQL Editor. **Only for an export
   destination**, then apply [sync.sql](backend/sync.sql) separately to the
   still-empty tables. The app never creates PostgreSQL schemas.
4. If a root `.env` does not already exist, copy [.env.example](.env.example)
   to `.env`. Put the restricted PostgreSQL URI only in that ignored local
   file. Use TLS for hosted services, URL-encode special password characters
   and follow provider-specific connection instructions. For Supabase, use
   **Connect** and the `chaim_app` role, including any required pooler suffix.
   Never use a service-role key, an administrator URI or a personal project.
5. Recreate the app deliberately with the startup command to load changed
   environment variables. Use Storage to start export or move to a prepared
   primary. Never repoint an active profile to a different database.

| Local variable | Storage menu and purpose |
| --- | --- |
| `DATABASE_URL` | **Supabase export**, export only. Preselected on first initialization if set. It never authorizes a primary switch. |
| `CHAIM_SUPABASE_URL` | **Supabase** |
| `CHAIM_LOCAL_URL` | **Local PostgreSQL**, including the optional Docker service |
| `CHAIM_POSTGRES_URL` | **PostgreSQL**, another compatible installation |
| `CHAIM_AZURE_URL` | **Azure PostgreSQL** |
| `CHAIM_AWS_URL` | **AWS PostgreSQL**, e.g. compatible RDS or Aurora PostgreSQL |
| `CHAIM_GOOGLE_URL` | **Google Cloud SQL** for PostgreSQL |

The named `CHAIM_*_URL` profiles can be prepared for primary use or export.
These labels do not provision cloud services. Hosted connectivity, TLS, role
permissions and provider-specific restrictions must be verified separately.

### Upgrade a PostgreSQL database from an earlier version

Replies, mentions and pinned messages added three message columns. Local
SQLite stores gain them automatically at startup. A PostgreSQL primary or
export destination prepared with an earlier [schema.sql](backend/schema.sql)
does not. ChaiM then stops at startup with "An administrator must apply
backend/upgrade.sql to this PostgreSQL database.", refuses to switch to it,
or shows "Retrying: an administrator must apply upgrade.sql to the
destination" for export.

As the **administrator** (never as `chaim_app`), apply
[upgrade.sql](backend/upgrade.sql) to each such database, for example via
Supabase SQL Editor. It only adds missing columns and an index, keeps all
existing data and is safe to run again. Never run `schema.sql` on an existing
database. Then recreate the app with the startup command.

### Optional local PostgreSQL service

Set `CHAIM_POSTGRES_ADMIN_PASSWORD` privately in `.env` before starting the
optional `postgres` profile. Only the database service receives that password,
not Go. It uses a separate `postgres-chat` volume, never the historical
`messages` volume. Start just this database for administrator preparation:

```powershell
docker compose -f infrastructure\compose.yml --profile postgres up -d --wait postgres
docker compose -f infrastructure\compose.yml --profile postgres exec postgres psql -U postgres -d chaim
```

Follow the fresh database steps above, then set `CHAIM_LOCAL_URL` to use
`chaim_app`, host `postgres`, port `5432`, database `chaim` on the internal
Docker network. To include the optional service when starting or stopping
ChaiM, add `--profile postgres` immediately before `up` or `stop`.

### SQLite primary with one-way export

Choose a prepared **One-way export** destination and **Apply export setting**.
Choose **Paused** to stop and the destination again to resume. Changes go to
normal PostgreSQL tables, including accounts and password hashes, session
digests, nickname claims, Communities, memberships, friendships, groups,
messages and attachments. Protect both copies. Staff appointments, global
grants and installation authority are not exported.

The worker checks about every five seconds. Local chat keeps working during
outages and ordinary failures retry after 30 seconds. The pending changes
survive restarts. **Export mirrors deletions; it is not a backup or two-way
sync.** Use **Refresh status** in Storage. An administrator can also check the
export destination:

```sql
SELECT exported_at, changed FROM public.chaim_sync;
```

`exported_at` advances on a copy, not an idle check. Pausing or switching
leaves the mirror at its last completed batch, which can lag behind chat.
Independent edits, another source or a conflicting checkpoint stop copying.
Do not clear the marker, merge data or reuse a mirror as a primary. Preserve
both copies and prepare a fresh destination if necessary.

### PostgreSQL primary and SQLite caches

With PostgreSQL primary, the app reads and writes there directly. If the
connection fails, sending pauses, the browser shows reconnection status and
keeps ordinary drafts. After recovery, review the conversation and send any
remaining draft yourself. ChaiM never switches to a separate writable history
on its own. At startup it waits for the selected PostgreSQL connection;
check the role, profile and installation identity if startup fails.

In **Storage > SQLite read cache** choose **Public channel directory** and/or
**Recent messages**. Both are off by default and require SQLite enabled.
The disposable cache holds at most 128 entries, up to 512 KiB each, for
30 seconds. It caches requests for up to 60 recent messages per user and
conversation, skipping conversations with queued messages. It checks the
primary for current access and freshness, never offers offline access, and
stores no session credentials or file bodies. If the cache is unavailable
the app can read directly from PostgreSQL. Turn both caches off before
choosing **Disable SQLite**. This does not remove previous stores.

## Backup, move and restore

- **Create backup now** makes a consistent snapshot in the private
  `/data/control/backups` folder. Check the completion status and UTC
  recovery point. Backups include password hashes, accounts, private chat,
  memberships, files and chat settings, not sessions, nickname claims,
  caches, export checkpoints, infrastructure credentials or installation
  authority. They are checksummed, **not encrypted**. Protect access and
  monitor space. There is no schedule, automatic pruning or browser download.
- **Switch database** moves current data. **Restore backup** replaces the
  active chat with the selected recovery point; newer changes will not be in
  the restored chat. Pick a **separate destination**: a new SQLite file
  (including for a local restore) or a fresh, prepared PostgreSQL profile.
  Re-enter the ChaiM Admin password and type `SWITCH` or `RESTORE`.
- ChaiM makes a safety snapshot, stages data, checks integrity, relationships,
  counts and Admin access, then pauses writes for cutover. A move reconciles
  changes made during preparation. A restore must belong to this installation,
  preserve current Admin accounts and passwords, and leave Commons with an
  enabled Admin owner. Current appointments and section grants are not
  replaced by older ones.
- Check the operation status. Failed verification leaves the original store
  selected. A successful cutover ends calls, clears caches, pauses export
  and keeps the previous store. A restore signs everyone out. Sign back in,
  check the expected data and explicitly reconfigure any caches or export.
  To move again use a fresh destination; never point the app back at a stale
  copy after new writes.

An on-host snapshot does not protect against loss of the host or its control
files. Keep a separate protected backup of the installation and data. Stop
the app before copying the entire local volume, including any SQLite journal
files, or use database-aware backup tools. Do not copy just a live SQLite file.

## Quick test mode

For hands-on testing, start with Docker Desktop running and no other
`chaim-check` session. In PowerShell from the repository root, run:

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
$check = @("compose", "--env-file", ".env.example", "-p", "chaim-check",
           "-f", "infrastructure\compose.yml", "-f", "infrastructure\compose.test.yml")
docker @check run --rm --build --service-ports app --test-mode
```

Leave that window open. When the app says **ChaiM ready**, open
[test ChaiM](http://127.0.0.1:33210). You go straight to **Sign in** with
Classic settings, no Operator code or registration needed.

| Account | Nickname | Password | Access |
| --- | --- | --- | --- |
| Test admin | `test_admin` | `test-admin-only` | ChaiM Admin, Global Settings and ChaiM Commons owner |
| Test user | `test_user` | `test-user-only` | Regular Commons member, no Global Settings |

Both accounts start in `#general`. Use separate browser profiles to sign in
as both at once. Avoid your personal ChaiM profile: browsers share sign-in
cookies across ports. **These passwords are public.** Keep the test app
local, use only disposable data and never reuse either password.

Press `Ctrl+C` to stop the app, then run this in the same PowerShell window
to stop the other test services:

```powershell
docker @check down
```

The test app uses temporary storage. Each new run starts fresh. The flag
requires the isolated `chaim-check` configuration, an empty data directory
and no external database profiles. Without the flag, fresh installations
still require Operator setup. Leave it off for the automated checks below.

## Isolated automated testing

The tests create accounts, messages and backups. Use only `chaim-check` with
the example environment and [test override](infrastructure/compose.test.yml).
It uses temporary app storage, Redis, separate PostgreSQL `database` (export)
and `primary` services, and test LiveKit ports. HTTP is `127.0.0.1:33210`,
signal `37880` and media TCP `37881`. Never use the personal app or a
hosted database. Use Docker Desktop, Node/npm, installed frontend dependencies
and Microsoft Edge on Windows.

In PowerShell from the repository root, start with no running `chaim-check`
project. Run the storage checks first. They need an empty test destination
and deliberately create a conflict; bring the test project down before
starting browser checks so those checks get a fresh destination.

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:ProgramFiles\nodejs;$env:Path"
$check = @("compose", "--env-file", ".env.example", "-f", "infrastructure\compose.yml",
           "-f", "infrastructure\compose.test.yml", "-p", "chaim-check")
docker @check down
if ($LASTEXITCODE -ne 0) { throw "Check the isolated Compose project" }
docker @check run --rm storage-check
$goResult = $LASTEXITCODE
docker @check down
if ($goResult -ne 0 -or $LASTEXITCODE -ne 0) { throw "Check the storage test results" }

npm.cmd --prefix frontend run typecheck -- --incremental false
if ($LASTEXITCODE -ne 0) { throw "Type checking failed" }
try {
    docker @check up -d --build --wait
    if ($LASTEXITCODE -ne 0) { throw "Check the isolated build and services" }
    $env:CHAIM_TEST_URL = "http://127.0.0.1:33210"
    $env:CHAIM_TEST_PASSWORD = node -p "require('node:crypto').randomBytes(16).toString('hex')"
    npm.cmd --prefix frontend test
    if ($LASTEXITCODE -ne 0) { throw "Browser checks failed" }
} finally {
    Remove-Item Env:CHAIM_TEST_PASSWORD, Env:CHAIM_TEST_URL -ErrorAction SilentlyContinue
    docker @check down
}
```

The tests authorize their own setup with a temporary password. Start fresh
for each run. Go exercises both engines, setup races, Admin handoff, grants,
expiry, export conflicts, cache freshness, failed transfers and restore.
Browser checks exercise Classic, IRC, Mixed, mobile navigation, private files,
live changes, calls with fake devices, an isolated PostgreSQL pause and draft
recovery. They don't test actual hosted services or remote-network calls.
Never add `-v` to `down`; these commands do not remove historical volumes.

## Known gaps

This is not a production-ready public service. Abuse/rate controls beyond
authentication attempts, broad moderation tools, user blocking, online GIF
search, custom emoji, production HTTPS, off-host recovery, formal security review
and remote-network call verification still need work. Stoat features still
missing, such as profile pictures, custom status and kicking, are listed in the
[feature baseline](FEATURE_BASELINE.md). Do not expose open guest
access to the public internet until appropriate deployment protections are in
place.
