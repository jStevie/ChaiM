# ChaiM guides

Practical guides for running and checking the current ChaiM application.
ChaiM is an independent React, TypeScript and Go chat app that grew from the
[original Stoat self-hosted fork](https://github.com/stoatchat/self-hosted).
The old Stoat deployment files are historical material; they are not ChaiM
setup instructions.

Start with the [project overview](README.md), the
[complete setup guide](TESTING_INSTRUCTIONS.md), the
[project map](PROJECT_MAP.md) and the [numbered screen map](COMPONENT_MAP.md).

## Contents

- [Start a normal installation](#start-a-normal-installation)
- [Try ChaiM without Operator setup](#try-chaim-without-operator-setup)
- [Choose a chat experience](#choose-a-chat-experience)
- [Control who can enter](#control-who-can-enter)
- [Manage Communities, channels and private chat](#manage-communities-channels-and-private-chat)
- [Reply, mention, format and pin messages](#reply-mention-format-and-pin-messages)
- [Use calls and local GIFs](#use-calls-and-local-gifs)
- [Delegate access without causing lockout](#delegate-access-without-causing-lockout)
- [Choose and protect a database](#choose-and-protect-a-database)
- [Back up, move or restore chat data](#back-up-move-or-restore-chat-data)
- [Put ChaiM behind a reverse proxy](#put-chaim-behind-a-reverse-proxy)
- [Customize ChaiM](#customize-chaim)

## Start a normal installation

Requirements: Windows PowerShell and Docker Desktop with Linux containers.
From the repository root:

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
docker compose -f infrastructure\compose.yml up -d --build --wait
```

Always use `-f infrastructure\compose.yml`. The root `compose.yml` starts the
old Stoat stack, not ChaiM.

A fresh ChaiM installation needs no `.env` file and uses SQLite. The Operator
who controls the Docker host must authorize the private first-run wizard:

```powershell
docker compose -f infrastructure\compose.yml exec app /chaim authorize
```

Keep the printed setup code private. Within ten minutes, open
[local ChaiM](http://127.0.0.1:3210), enter the code, create the first ChaiM
Admin and review the starting settings. The first Admin owns ChaiM Commons.
Public entry remains closed until setup succeeds. The setup code expires and
cannot reopen setup after initialization.

Stop the application without deleting its private data:

```powershell
docker compose -f infrastructure\compose.yml stop
```

Do not remove the `local-chat` volume or its installation controls unless you
deliberately intend to erase that installation. Do not start or modify Stoat
services when working on ChaiM.

## Try ChaiM without Operator setup

Use the isolated test configuration for a quick hands-on installation. Do not
use it for real accounts or private conversations.

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
$check = @("compose", "--env-file", ".env.example", "-p", "chaim-check",
           "-f", "infrastructure\compose.yml", "-f", "infrastructure\compose.test.yml")
docker @check run --rm --build --service-ports app --test-mode
```

Open [test ChaiM](http://127.0.0.1:33210) and use the public test accounts
documented in [Quick test mode](TESTING_INSTRUCTIONS.md#quick-test-mode).
Both accounts start in `#general`; only `test_admin` can open Global Settings.

Leave the command window open while testing. Press `Ctrl+C`, then remove the
other temporary test services:

```powershell
docker @check down
```

The flag refuses an existing installation or an external database profile.
Without `--test-mode`, a fresh installation still requires Operator setup.

## Choose a chat experience

Sign in as a ChaiM Admin and open **Global Settings** above the profile area.
On mobile, open navigation first. Presets are editable starting points, not
permanent modes.

| Preset | What people see |
| --- | --- |
| **Classic** | Account-based entry, ChaiM Commons, Communities, Friends and private groups. |
| **IRC** | Guest nicknames, top-level channels, slash commands and nickname conversations. |
| **Mixed** | Guest channels together with registered accounts, Communities and social features. |

Choose a preset or individual switches, select **Review changes**, read the
effects and choose **Apply changes**. If another Admin saved a new revision,
reload the settings before reviewing again. Settings changes apply live; there
is no application restart.

Common choices include:

- **Accounts:** guest access, registration, nickname changes and recovery.
- **Communities:** navigation, Commons enrollment, invitations, creation,
  roles, bans and restoration.
- **Channels & messages:** top-level channels, history, slash commands,
  uploads, GIFs, reactions, replies, mentions, text formatting and pins.
- **Social:** Friends, direct messages, offline delivery and private groups.
- **Calls:** voice, camera and screen sharing.
- **Appearance:** display names, grouped members, themes, alerts, emoji and
  searching loaded messages.

When an account invitation is required, open **Global Settings > Invites** to
create a one-use code. Each code expires after seven days. From the Home
screen, a listed Community can be joined directly; Community Owners control
the listing and description from Community settings.

Turning off guest entry requires separate confirmation because active guest
sessions and calls end immediately. Hiding a private conversation type does
not publish, transfer or delete its existing history and files.

## Control who can enter

ChaiM does not currently have a single invite-code switch for installation
registration. Combine the available settings to control entry:

- Turn off **Allow guest entry** to require registered accounts.
- Turn off **Allow public registration** after everyone expected has an
  account.
- Keep sign-in available. Disabling registration does not remove existing
  accounts.
- If another person must join later, enable registration temporarily, have
  them create and verify their account, then turn it off again.

Use Community invitation codes for Community membership. Community invitations
do not create an installation account by themselves. A registered account is
still required for Classic-style access.

To keep one top-level channel private, do not use the public registration
switch as a substitute for channel or conversation permissions. Use
account-only Community channels or a named private group when appropriate.

## Manage Communities, channels and private chat

ChaiM distinguishes several conversation types:

- A **top-level channel** is IRC-style, can be temporary and can be registered
  by its owner.
- A **Community channel** persists inside its Community and inherits Community
  membership.
- A **direct conversation** has exactly two original participants.
- A **named private group** has explicit registered-account membership.

A top-level `#general` and the `#general` in ChaiM Commons are unrelated.
Unregistered top-level channels disappear when their last member leaves.
Registered owners can retain channel settings and optionally keep history.

With slash commands enabled, `/help` lists the current commands. Never type a
password in a normal message. Identity commands open password forms.

Community Owners and Moderators control membership within that Community only.
Those roles do not automatically grant installation-wide Global Settings
access. Friends-only direct messages and group invitations remain independent
requirements even if the Friends interface is later hidden.

## Reply, mention, format and pin messages

Each feature has its own switch under **Global Settings > Features >
Channels & messages**. All four start on.

- **Reply:** hover a message and choose the reply arrow (on touch screens the
  message buttons are always shown). "Replying to …" appears above the
  message box; × or Escape cancels. The sent message shows a short quote.
  Select it to jump to the original, which must be within the loaded messages.
- **Mention:** type `@` and the username of someone who can see the
  conversation, for example `@test_admin`. Their copy of the message is
  highlighted and the conversation shows a red `@` count in the sidebar
  until they read it. Unknown names stay plain text. Editing a message
  updates who is mentioned.
- **Format:** `**bold**`, `*italic*`, `~~strikethrough~~`, `` `code` ``,
  a code block between lines of three backticks, `> quote` at the start of a
  line and `||spoiler||`, which stays hidden until selected. Web addresses
  starting with `http://` or `https://` become links that open in a new tab.
  With formatting off, people see the text exactly as typed.
- **Pin:** in channels, Owners and Moderators use the pin button on a message.
  In direct messages and private groups anyone in the conversation can pin.
  The pin button in the header lists up to 50 pinned messages; select one to
  jump to it.

Turning a switch off hides the controls and blocks new replies or pins.
Existing replies and pins are kept and reappear when the switch is turned
back on. Mentions typed while **mentions** is off are not recorded.

## Use calls and local GIFs

Calls are individually configurable. Voice can be enabled while camera and
screen sharing remain off. Camera and microphone start off for each call.
Changes to call permissions affect active calls, not just the visible buttons.

To allow local GIF uploads:

1. Open **Global Settings > Features > Channels & messages**.
2. Enable **Upload local GIFs**.
3. Save and review the change.

ChaiM validates GIF file content. There is no online GIF-provider setting.
Uploads other than GIFs have their own switch.

The call service uses LiveKit, Redis still handles ordinary live updates, and
the Go application issues the call token and checks membership. The current
Compose configuration is local and has not been verified for public
Internet calls.

## Delegate access without causing lockout

Global Settings has six chat sections plus **Cache**, **Export** and **Backup**.
A ChaiM Admin can grant those sections independently under **Permissions**.

1. Enter a registered nickname.
2. Select the sections to grant.
3. Confirm replacement of the account's current access.
4. Save section access.

Clear all sections to revoke delegated access. A Section Manager cannot grant
sections to anyone else. Backup access permits creating a backup, not
downloading or restoring it. Only a ChaiM Admin can switch the primary,
disable SQLite or restore.

Staff, Community and channel roles do not imply Global Settings permission.
Only the ChaiM Operator can appoint another Admin or perform private recovery.
The Operator commands are local Unix-socket commands:

```powershell
docker compose -f infrastructure\compose.yml exec app /chaim staff helper
docker compose -f infrastructure\compose.yml exec app /chaim appoint new_admin
docker compose -f infrastructure\compose.yml exec app /chaim recover admin_name
```

After appointing an Admin, have that account sign out and sign back in before
retiring the previous Admin. When transferring ChaiM Commons ownership,
include another verified Admin as the final argument:

```powershell
docker compose -f infrastructure\compose.yml exec app /chaim retire old_admin new_admin
docker compose -f infrastructure\compose.yml exec app /chaim disable account_name
docker compose -f infrastructure\compose.yml exec app /chaim enable account_name
```

ChaiM refuses changes that would leave no working Admin. Recovery resets an
appointed Admin's password and ends active sessions and calls; it does not
reopen public setup. Deliver the printed password privately.

## Choose and protect a database

SQLite is the default primary. A local installation can continue without
Supabase or other remote credentials. PostgreSQL, Supabase and compatible
managed providers are optional.

In PostgreSQL mode, Go connects only with the restricted `chaim_app` role.
Never put a PostgreSQL administrator URI or Supabase service-role key in
ChaiM. A fresh, empty destination must be prepared separately before the app
can use it.

Connection variables belong in the ignored root `.env`, not in source or chat.
Start from [.env.example](.env.example). Available profiles include:

- `DATABASE_URL` for export only.
- `CHAIM_SUPABASE_URL`.
- `CHAIM_LOCAL_URL`.
- `CHAIM_POSTGRES_URL`.
- `CHAIM_AZURE_URL`.
- `CHAIM_AWS_URL`.
- `CHAIM_GOOGLE_URL`.

In **Global Settings > Storage**, SQLite-primary installations can select a
prepared destination for protected, one-way export. Export mirrors changes and
deletions, retries ordinary outages and stops on an ownership or independent
change conflict. It is not a backup and it is not two-way synchronization.

With a PostgreSQL primary, writes pause during a connection outage rather than
silently creating another history. Optional disposable SQLite caches can
hold a small, short-lived copy of the directory and recent messages. They
check PostgreSQL permissions and freshness and never authorize offline access.

Follow [Optional PostgreSQL connections](TESTING_INSTRUCTIONS.md#optional-postgresql-connections)
for preparation. Never run [schema.sql](backend/schema.sql) against an active
or historical database. It is initial schema for a new, empty destination.
A database prepared for an earlier ChaiM version needs the administrator to
apply [upgrade.sql](backend/upgrade.sql) once; see
[Upgrade a PostgreSQL database](TESTING_INSTRUCTIONS.md#upgrade-a-postgresql-database-from-an-earlier-version).

## Back up, move or restore chat data

A ChaiM Admin can use **Global Settings > Storage** to create a private
on-demand backup. The checksum, recovery point and operation status appear in
the interface. A backup includes chat data and attachment bodies but excludes
sessions, infrastructure credentials and installation authority.

Backups are private and checksummed, not encrypted. There is no schedule,
pruning, unrestricted browser download or automatic off-host copy. Protect
the `local-chat` volume and keep a separate disaster-recovery copy.

Switching the primary prepares a separate destination and verifies counts,
relationships, Admin access and attachment integrity. It retains the previous
store and ends active calls at cutover. Restore signs everyone out and returns
the chat to the selected recovery point. Newer chat is not present in an
older restore point.

Before moving or restoring:

1. Create and verify a fresh backup.
2. Choose a separate prepared destination, never an active stale copy.
3. Re-enter your Admin password and type `SWITCH` or `RESTORE`.
4. Wait for verification and completion.
5. Sign in again and reconfigure export and caches explicitly.

Follow [Backup, move and restore](TESTING_INSTRUCTIONS.md#backup-move-and-restore)
for the full safeguards. Database backups do not replace the private
installation control file, Admin appointments or Operator authority.

## Put ChaiM behind a reverse proxy

The supplied Compose file deliberately binds ChaiM to `127.0.0.1`; it is not
a complete production web-hosting configuration.

ChaiM uses separate endpoints and ports:

| Traffic | Default local endpoint | Requirement |
| --- | --- | --- |
| HTTP, API and live-update WebSocket | `127.0.0.1:3210` | Proxy normal requests and keep WebSocket upgrades on `/api/live`. |
| Authenticated LiveKit signaling proxy | `127.0.0.1:17880` | Proxy WebSocket upgrades for `/api/media/{channel}/...` separately. |
| LiveKit TCP media | `127.0.0.1:17881` | Must be reachable through TCP transport; it is not ordinary HTTP. |

The browser derives the signaling port returned by the application. The
Go application checks the request origin and expected HTTP port, and the
current proxy behavior has not been verified through a remote network.
Changing only an NGINX `location` is therefore not a complete deployment.

Before exposing ChaiM through a proxy, use a staging installation and verify:

- HTTPS for the main application and live-update WebSocket.
- HTTPS/WSS on the signaling port.
- TCP media forwarding on the LiveKit TCP port.
- Correct public host and origin values.
- Session cookies, reconnects and reconnect authorization.
- Calls after opening on a second device or network.
- Disabled guest, Community membership, ban and friendship rules.
- Firewall rules, rate protection and a way to keep Operator controls private.
- A separate host and control-volume backup.

Do not expose open guest access to the public Internet until those checks are
complete. ChaiM is still a local-development implementation; production
reverse-proxy automation, public HTTPS and remote-network call verification
are known gaps.

## Customize ChaiM

ChaiM's browser interface is built from the TypeScript and React files under
[frontend/src](frontend/src). Appearance switches live in **Global Settings**
and personal themes and desktop alerts live in **My Settings**.

There is no supported custom-assets submodule or separate desktop client. The
ChaiM browser interface is the supported client. For development-only changes,
run:

```powershell
npm.cmd --prefix frontend run typecheck
npm.cmd --prefix frontend run build
```

Use the isolated test instructions for work that creates accounts or messages:

```powershell
$env:CHAIM_TEST_URL = "http://127.0.0.1:33210"
```

Never point those browser tests at the personal app, a Supabase project or a
hosted database. See [Isolated automated testing](TESTING_INSTRUCTIONS.md#isolated-automated-testing)
for the complete guard and cleanup workflow.
