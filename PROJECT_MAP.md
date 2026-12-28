# ChaiM project map

**Start here:** [Open ChaiM](http://127.0.0.1:3210) |
[Testing instructions](TESTING_INSTRUCTIONS.md) |
[Numbered screen map](COMPONENT_MAP.md)

ChaiM is an independent chat application. It has its own accounts, messages
and settings. No Stoat service or account is needed. The old root
[Compose file](compose.yml), [README](README.md) and [setup script](generate_config.sh)
belong to the previous platform. Do not use them to launch ChaiM.

## Where a change belongs

| What you want to change | Where to look first | What to keep separate |
| --- | --- | --- |
| What a button looks like | [Screen map](COMPONENT_MAP.md) and [React components](frontend/src/components) | What happens on the server |
| Registration, passwords, sign-in and profiles | [Accounts](backend/accounts.go) | In-app server invitations |
| Servers, channels, invite codes and roles | [Servers](backend/spaces.go) | Friend requests and private groups |
| Friend requests, private chats and groups | [Social features](backend/social.go) | Public channel membership |
| Sending, editing, deleting, reading and reacting | [Messages](backend/messages.go) | How messages look in 04 |
| Upload limits and downloads | [Files](backend/files.go) | The attachment button in 05A |
| Who can join a call | [Call permissions](backend/calls.go) | [Media connection](infrastructure/calls.yaml) and controls in 10 |
| Presence, unread counts and alerts | [Live updates](backend/live.go), [chat data](backend/state.go) and [browser updates](frontend/src/hooks/useChat.ts) | Browser notification permissions |
| Starting the local app | [ChaiM services](infrastructure/compose.yml) and [build steps](infrastructure/Dockerfile) | The unused root deployment |

## What happens when I press Send?

1. **05 Message Composer** sends your draft from React using the
   [browser request helper](frontend/src/lib/chat.ts). Next.js builds the
   [page](frontend/src/app/page.tsx); [Go](backend/main.go) serves it and
   handles requests on the same address.
2. Go checks your sign-in and channel membership, then stores the message in
   PostgreSQL. The [database layout](backend/schema.sql) defines what is kept.
3. Redis tells the connected members that something changed. Their browsers
   get an update over a live connection called a WebSocket, then fetch the
   messages they're allowed to see. **04 Message History** displays them.
4. LiveKit handles voice, video and screen sharing separately. A text message
   does not turn on the camera or microphone.

## How to stay in control

1. **Identify.** Describe one change and what should stay the same. A cropped
   screenshot with private details hidden is enough if you don't know the name.
2. **Review.** Ask for the target, files, side effects and a way to check the
   result. If the target is wrong, correct it before approving any edits.
3. **Approve just that plan.** For example: "Approved for this server's sign-up
   rule only. Don't restart anything." Applying a change to a running service
   may need a separate step.
4. **Check.** In VS Code, open **Source Control** (`Ctrl+Shift+G`). Compare the
   changed files before and after the work with the approved list. Ask for an
   explanation of any extra files before keeping the changes.
5. **Save a good version.** Once satisfied, ask for a Git commit of only the
   approved files. This is a save point for tracked files, **not** a backup
   of accounts, messages, uploads or private keys. Those live in Docker
   volumes. Back those up separately and privately.

The [Copilot instructions](.github/copilot-instructions.md) describe this
workflow for the assistant. They guide its behavior but don't lock files.
