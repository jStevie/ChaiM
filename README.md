# ChaiM

An independent, self-hosted chat and communications application built with
React, Next.js, TypeScript and Go.

**[Open the local app](http://127.0.0.1:3210)** |
[Testing instructions](TESTING_INSTRUCTIONS.md) |
[Project map](PROJECT_MAP.md) |
[Numbered screen map](COMPONENT_MAP.md)

## About ChaiM

ChaiM provides servers, text channels, direct and group conversations, friends,
file sharing, reactions and voice/video calls. The current version is a working
local first version intended for development and testing.

It does not require a Stoat service or Stoat account.

## Project origin

ChaiM's original repository fork came from the
[Stoat self-hosted project](https://github.com/stoatchat/self-hosted). The
original deployment files remain in the repository for historical reference,
and the previous `main` branch history is preserved on the `origin` branch.
The current ChaiM application is an independent implementation built with
React, Next.js and Go.

## Technology

| Area | Technology |
| --- | --- |
| Interface | React 19 and TypeScript |
| Frontend framework | Next.js 16 |
| Backend and API | Go 1.26 |
| Persistent data | PostgreSQL |
| Live updates | Redis and WebSockets |
| Voice, video and screen sharing | LiveKit |
| Local deployment | Docker Compose |

Next.js creates a static frontend build. The Go application serves that build
and the API from the same address, so there is no separate Node.js web server in
the running ChaiM stack.

## Start ChaiM

### Requirements

- Windows with PowerShell
- Docker Desktop running with Linux containers

From the repository root, run:

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
docker compose -f infrastructure\compose.yml up -d --build --wait
```

Then open [http://127.0.0.1:3210](http://127.0.0.1:3210).

The first account registered becomes the owner of **ChaiM Commons**. New
accounts begin as members of that server. See
[TESTING_INSTRUCTIONS.md](TESTING_INSTRUCTIONS.md) for the walkthrough.

> [!IMPORTANT]
> Always include `-f infrastructure\compose.yml`. The Compose file at the
> repository root belongs to the previous Stoat installation and is not the
> ChaiM deployment.

To stop ChaiM while preserving accounts, messages, uploads and generated
credentials:

```powershell
docker compose -f infrastructure\compose.yml stop
```

Do not remove the ChaiM Docker volumes unless you intentionally want to erase
the local data.

## Project structure

```text
ChaiM
|-- frontend/        React, Next.js and browser tests
|-- backend/         Go server, API and database schema
|-- infrastructure/  ChaiM Docker and LiveKit configuration
|-- PROJECT_MAP.md   Plain-English architecture map
|-- COMPONENT_MAP.md Numbered interface map
`-- TESTING_INSTRUCTIONS.md
```

The old Stoat deployment files remain in the repository root for historical
reference. They are not used by the ChaiM commands above. The previous `main`
history is also preserved on the `origin` branch.

## Current features

- Registration, login, sessions and profile editing
- Servers, channels and invitation codes
- Owner, moderator and member roles
- Persistent, live channel messages
- Message editing, deletion and reactions
- Unread message counts
- Friends, private chats and named group conversations
- File and local GIF uploads
- Emoji picker
- Voice, camera and screen-sharing calls
- Message search within loaded history
- Browser notifications while the app is open
- Daylight, Midnight and High Contrast themes
- Responsive layout and keyboard-accessible message entry

## Known limits

This version is not production-ready and does not yet provide complete feature
parity with established chat platforms. Important gaps include:

- Password recovery, email verification and multi-factor authentication
- Custom roles and granular channel permissions
- Channel categories
- Full-history search
- User blocking and advanced group administration
- Online GIF search, custom emoji and automated file scanning
- Remote-network call verification and production call configuration
- Push notifications while ChaiM is closed
- Comprehensive moderation logs and site administration
- Production security review, HTTPS, backups and public deployment testing

Use [TESTING_INSTRUCTIONS.md](TESTING_INSTRUCTIONS.md) for the current test
scope and limitations.

## Making a focused change

The project is organized so a request can identify one screen area or behavior
without changing the rest of the application.

1. Use [COMPONENT_MAP.md](COMPONENT_MAP.md) for interface elements.
2. Use [PROJECT_MAP.md](PROJECT_MAP.md) for application behavior and services.
3. Describe one change and what must stay the same.
4. Ask for the target, affected files, side effects and verification plan.
5. Approve only that plan before edits begin.

For example:

> In **05B Message Input** on desktop, show two visible lines instead of one.
> Keep the attachment and send buttons where they are. Do not change Enter or
> the mobile layout. Show me the plan before editing.

Repository-specific assistant guidance is kept in
[.github/copilot-instructions.md](.github/copilot-instructions.md).

## Development checks

Frontend checks:

```powershell
npm.cmd --prefix frontend run typecheck
npm.cmd --prefix frontend run build
```

The Playwright browser suite creates accounts, messages and files:

```powershell
npm.cmd --prefix frontend test
```

Only run that suite against a disposable ChaiM instance, not the personal local
installation. The isolated test procedure is documented in
[TESTING_INSTRUCTIONS.md](TESTING_INSTRUCTIONS.md).

## Data and credentials

Local application data lives in Docker volumes. ChaiM stores passwords using
bcrypt, uses HTTP-only cookies and creates server-side sessions. Generated
service credentials and call keys are also kept in Docker volumes.

Do not commit private configuration, credentials, database dumps, session
cookies, invitation codes or personal messages.

## License

See [LICENSE](LICENSE).
