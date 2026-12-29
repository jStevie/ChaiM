# ChaiM screen map

Use a number, a name, or a screenshot to point to one part of the app.
You don't need to know a filename.

Open [local ChaiM](http://127.0.0.1:3210). A new installation starts at 13.
After setup, use 08 to sign in, register or enter as a guest if offered.
This diagram shows a wide layout with Communities enabled. On small screens
use the menu for navigation or the people button for 06.

```text
+----+--------------------+--------------------------+---------+
| 01 | 02 Conversation    | 03 Channel Header        | 06      |
|Home| Sidebar            | 10 Call (when joined)    | Member/ |
| +  | Home: Friends,     +--------------------------+ Search/ |
|User| Saved Notes, DMs   | 04 Message History       | Pins    |
|    | Community: channels|                          | Panel   |
|    | 12 Global Settings +--------------------------+         |
|    | 07 Profile / 11    | 05 Message Composer      |         |
+----+--------------------+--------------------------+---------+
```

## Pick the smallest part

| Number and name | What to point at | Easy to confuse with |
| --- | --- | --- |
| **01 Communities** | Home first, your profile/status control directly below it, then Community shortcuts with unread or mention counts, create/join and discovery | Home's Friends and Saved Notes in 02; Community is the new name for a server |
| **02 Conversation Sidebar** | Home shows Friends, Saved Notes and private conversations. A selected Community shows its own channels and settings. Top-level channels remain available when applicable | The active channel shown in 03 |
| **03 Channel Header** | Current conversation, call, loaded-message search and pinned-message/member-panel controls; search and pins attach beside the chat | Channel list in 02 |
| **04 Message History** | Posted messages, author names, identity labels, timestamps, replies, highlighted mentions, text formatting, Pinned labels, reactions or attachments, and the Reply and Pin actions | The draft in 05 |
| **05 Message Composer** | Where you type messages and IRC-style slash commands | Messages already sent in 04 |
| **06 Member List** | Grouped or ungrouped people, identity cards, private messages, friend requests, roles and Community bans | Community Owner/Moderator powers cover one Community; Channel Owner/Moderator powers cover one channel |
| **07 My Profile** | Rail status/profile control plus the lower sidebar account control | Other people in 06 |
| **08 Account** | Sign in, register, recover a nickname or enter as a guest | First-run setup in 13 |
| **09 Friends** | Send, accept, cancel or remove requests, message accounts or nicknames and create named private groups. May say **New conversation** when Friends is off | Existing private chats in 02 |
| **10 Call Panel** | Microphone, camera, screen sharing and hang-up controls | The phone button in 03 that starts a call |
| **11 My Settings** | User, Client, Bots, Feedback and Advanced destinations in a vertical settings layout | Installation-wide changes in 12 and Community settings in 02 |
| **12 Global Settings** | Above 07 for ChaiM Admins and Section Managers. Features, editable presets, review, permissions, storage and recent activity as authorized | Staff and moderation roles alone don't open this menu |
| **13 First-run setup** | One-use Operator code, first ChaiM Admin, Commons ownership and defaults | Normal sign-in in 08 |
| **14 Home** | Home/Friends-style landing, Saved Notes and shortcuts back to direct, group and Community conversations | A channel conversation in 03-05 |

The Community bar can be hidden without hiding the Community channel lists.
Turning off a conversation type hides its history and files. A friends-only
private conversation becomes read-only when the friendship ends; the call and
composer disappear. During a database interruption, 05 keeps the text draft
but disables Send.

### Inside 05: Message Composer

| Call it | Meaning |
| --- | --- |
| **05A Attachment Button** | Add a file |
| **05B Text Input** | The cursor, draft and hint text; Enter sends and Shift+Enter adds a line |
| **05C Emoji Button** | Opens the emoji picker |
| **05D GIF Button** | Choose a GIF from your computer, not an online search |
| **05E Send Button** | The visible send control |
| **05F Slash Commands** | Enter `/join`, `/part`, `/nick`, `/msg`, `/identify`, `/recover` or `/help` here |
| **05G Reply Bar** | "Replying to …" above the text input after choosing Reply in 04; × or Escape cancels |

Password entry for `/identify`, `/recover` and `/register` opens a secure form;
passwords are not sent as chat messages.

## Which file controls it?

| Number | React source | Styling to check first |
| --- | --- | --- |
| 01 | [Communities](frontend/src/components/Communities.tsx) and [Navigation](frontend/src/components/Navigation.tsx) | `.community-rail`, `.rail-home`, `.rail-profile`, `.community-heading` |
| 02 | [ChannelSidebar](frontend/src/components/Navigation.tsx) and [Friends](frontend/src/components/Friends.tsx) | `.sidebar`, `.channels`, `.channel`, `.sidebar-home-row` |
| 03 | [ChatHeader](frontend/src/components/ChatHeader.tsx) | `.chat > .bar`, `.utility-panel`, `.pin-entry` |
| 04 | [MessageHistory](frontend/src/components/MessageHistory.tsx) and [message formatting](frontend/src/components/Formatted.tsx) | `.history`, `.message`, `.actions`, `.body`, `.mention`, `.reply-quote`, `.pinned` |
| 05, 05A-G | [MessageComposer](frontend/src/components/MessageComposer.tsx) | `.compose`, `.compose textarea`, `.replying` |
| 06 | [MemberList](frontend/src/components/MemberList.tsx) | `.members`, `.people` |
| 07, 11 | [MyProfile](frontend/src/components/Navigation.tsx) and [Preferences](frontend/src/components/Preferences.tsx) | `.profile`, theme variables |
| 08 | [Account](frontend/src/components/Account.tsx) | `.entry`, `.welcome`, `.account` |
| 09 | [Friends](frontend/src/components/Friends.tsx) | `.friend`, `.stack` |
| 10 | [CallPanel](frontend/src/components/CallPanel.tsx) | `.call`, `.streams` |
| 12 | [GlobalSettings](frontend/src/components/GlobalSettings.tsx) and [entry button](frontend/src/components/Navigation.tsx) | `.global-entry`, `.global-settings`, `.settings-group` |
| 13 | [Setup](frontend/src/components/Setup.tsx) | `.setup`, `.entry`, `.account` |
| 14 | [Home](frontend/src/components/Home.tsx) | `.home-view`, `.home-content`, `.home-entry` |

[The page](frontend/src/app/page.tsx) puts the parts together.
[Colors and layout](frontend/src/app/globals.css) and
[shared controls](frontend/src/components/Common.tsx) can affect multiple
screens. For example, changing every text box could change sign-in as well as
05B. Ask for a change scoped to 05B instead.

## Copy this request

> On **[screen and device]**, change **[number or name]** from **[what I see]**
> to **[what I want]**. Keep **[nearby things]** unchanged. Tell me what you
> think I mean and wait for approval before editing.

Example: "In desktop channel chats, make **05B Text Input** taller so I can
see two lines before scrolling. Keep the buttons, private messages and Enter
key behavior unchanged. Show me the plan first."

If you only know the location, try: "I circled the icon in this screenshot.
Tell me its name and what else uses it. **Don't edit anything.**"
