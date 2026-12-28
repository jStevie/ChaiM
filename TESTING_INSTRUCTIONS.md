# ChaiM testing instructions

**[Open ChaiM on this computer](http://127.0.0.1:3210)** | [Screen numbers](COMPONENT_MAP.md) | [Project map](PROJECT_MAP.md)

Use a normal Edge window first. Keep Docker Desktop running. This is a
private local build, not a public website. You don't need a Stoat login.
Use test information and a unique test password, not real private content.

## First five minutes

1. **Create your account.** Use 3-24 letters, numbers or underscores and a
   password of at least 10 characters. Keep it somewhere safe. There is no
   password reset yet. The first account owns **ChaiM Commons**.
2. **Send a message.** In **general**, type in **05B**. Press Enter to send,
   or Shift+Enter for a new line. Refresh the page. The message should stay.
3. **Play the other person.** Press `Ctrl+Shift+N` in Edge for an InPrivate
   window. Open the same address and create a different account. Two normal
   tabs share one login, so use one normal and one InPrivate window.
4. **Put the windows side by side.** Send messages both ways. They should
   appear without refreshing. If the sidebar disappears, use the menu at
   top left. Use the people icon at top right to see members.
5. **Try a small design change request.** Look up the screen number, then
   use the example below. You can also circle a control in a screenshot.

## What to try next

| Area | Try this | Expected result |
| --- | --- | --- |
| 01 Servers | Choose **+**, create a server, copy its invite code in 02. Use **+** in the other window and join with that code. | The second account only sees the new server after joining. |
| 02 Channels | As owner, use **+** beside Channels. Check the other window. | The new channel appears for members. Ordinary members cannot create channels. |
| 03 Search | Use the magnifier. Search for a word you sent. | Matching items from the loaded chat appear. |
| 04 Messages | Hover over a message. Try a reaction, edit your text, then delete it. | Both windows update. Moderators can also delete other people's posts in their server. |
| 05 Files and emoji | Use the paperclip, GIF button or smiley. Send a small non-sensitive file. | Images and GIFs preview. Other files download. One file per message, up to 5 MB. GIFs come from your computer. |
| 06 Members | Select a person's name in your test server. Set their role to moderator. | They can create a channel. If you test a ban, use **Server settings** as owner to restore them. |
| 07 and 11 Profile | Click the gear. Change your display name, bio and theme. Try Midnight and High contrast. | The name updates for others. The theme stays on your browser. |
| 08 Account | Sign out via the gear and sign back in. | Your account and chat history are still there. |
| 09 Friends | Send a request using the other account's username. Accept there. Select the friend and open a private chat. | Both see a private chat. For a group, use a third account in another browser, select at least two accepted friends and enter a group name. |
| 10 Calls | Click the phone in the same channel in each window. | Both users join with camera and microphone off. Only enable devices intentionally. Switching chats or hanging up leaves the call. |
| Alerts | Enable desktop alerts in settings and allow them in the browser. Move focus to the other window and send a message. | While the app is open, a background window can show a generic alert without message text. Check Windows notification settings if none appear. |

For calls, use headphones to avoid feedback. Share only a non-sensitive
window. The automated checks use synthetic media, not your devices.

## Tell the assistant what to change

> In **05B** on desktop, I want two visible lines instead of one. Keep the
> attachment and send buttons where they are. Do not change Enter or the
> mobile layout. Show me the plan before editing.

For a new feature, describe **where it goes**, **who can use it** and
**what you expect to happen**. For a problem, include the steps, expected
result and actual result. Hide usernames, passwords, invite codes and private
content in screenshots.

## If the site is not running

Open Docker Desktop. In VS Code, open the ChaiM folder on branch
`chaim-rebuild`, choose **Terminal > New Terminal** and paste this into
PowerShell:

```powershell
$env:Path = "$env:LOCALAPPDATA\Programs\DockerDesktop\resources\bin;$env:Path"
docker compose -f infrastructure\compose.yml up -d --build --wait
```

Reopen [ChaiM](http://127.0.0.1:3210). Use that same command after
approved source changes to rebuild the local app. If there is an error,
share the error text without secrets. To stop ChaiM without deleting data:

```powershell
docker compose -f infrastructure\compose.yml stop
```

Always include `-f infrastructure\compose.yml`. The root Compose file
starts the **old platform** instead. Don't delete Docker volumes: they
contain your local accounts, messages, uploads and generated private keys.

## Feature checklist and limits

The roadmap is implemented as a **local first version**, not a complete
replacement for every Stoat feature.

| Roadmap | Available to test | Not covered yet |
| --- | --- | --- |
| 1-2 Foundation and interface | Independent Docker stack, Go, React, Next.js and numbered components | Public hosting and native mobile apps |
| 3 Accounts | Registration, login, profile and sign-out | Recovery, email verification, multi-factor login |
| 4 Servers and permissions | Invite codes, text channels, owner/moderator/member roles | Custom roles, per-channel overrides and categories |
| 5 Messaging | Live text, persistent history, edit/delete, unread counts, search | Search beyond loaded history; the browser loads at most 500 recent messages |
| 6 Friends | Friend requests, private chats and named groups | Blocking, removing group participants and group administration |
| 7 Media | File uploads, local GIFs, reactions and emoji | Online GIF catalog, custom emoji and file scanning |
| 8 Calls | Voice, camera and screen sharing in a chat | Remote-network calls, physical device validation and immediate server-side eviction from active calls |
| 9 Administration | Bans, restored members, replaced invites, moderation and browser alerts | Background push when closed, audit log and site-wide admin console |
| 10 Personalization | Three themes, responsive layout, keyboard controls and labels | Full accessibility audit and user-created themes |
| 11 Delivery | Local builds, browser tests and restart checks | Load testing, production security review, HTTPS, backup recovery and public deployment |

## Automated checks for the assistant

The [browser suite](frontend/tests/chat.spec.ts) **creates accounts, messages
and files**. Only run on a disposable ChaiM instance. The suite uses the same
local ports as your app. Get approval to stop the personal instance first,
then start a separate test project with
`docker compose -f infrastructure\compose.yml -p chaim-check up -d --build --wait`.
Confirm `chaim-check-app-1` owns port 3210 before running tests.
From the project root run `npm.cmd --prefix frontend ci` if dependencies are
missing, `npm.cmd --prefix frontend run typecheck` and
`npm.cmd --prefix frontend test`. Windows uses Edge. Tests simulate the
notification API and devices and check actual playback in the other browser.
Stop the disposable project using the same `-p chaim-check` selector with
`down`, then restore the personal instance with the start command above.
