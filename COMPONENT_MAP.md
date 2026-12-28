# ChaiM screen map

Use a number, a name, or a screenshot to point to one part of the app.
You don't need to know a filename.

Open [local ChaiM](http://127.0.0.1:3210) and sign in. This diagram shows
the wide layout. On a small screen, open the menu for 01, 02 and 07, or
use the people button for 06. See the [testing guide](TESTING_INSTRUCTIONS.md).

```text
+---------+----------------+---------------------------+-----------+
| 01      | 02             | 03 Chat Header            | 06        |
| Server  | Channel        +---------------------------+ Member    |
| Sidebar | Sidebar        | 04 Message History        | List      |
|         |                |                           |           |
|         |                |    People and messages    |           |
|         +----------------+---------------------------+           |
|         | 07 My Profile  | 05 Message Composer       |           |
+---------+----------------+---------------------------+-----------+
```

## Pick the smallest part

| Number and name | What to point at | Easy to confuse with |
| --- | --- | --- |
| **01 Server Sidebar** | Server icons, add server button, unread badges | The channels inside one server |
| **02 Channel Sidebar** | Channel names, unread counts, invite code, server settings, Friends and private chats | The row of icons in 01 |
| **03 Chat Header** | Current chat, search, phone and member list buttons | The server name in 02 |
| **04 Message History** | A posted message, author name, avatar, timestamp, reaction or attachment | The draft you're typing in 05 |
| **05 Message Composer** | The area where you write a new message; see below | Already sent messages in 04 |
| **06 Member List** | Other people's names, avatars, roles or status indicators | Avatars beside messages in 04 |
| **07 My Profile** | Your initials, connection status and settings gear | Other members in 06 |
| **08 Account** | Sign-up and sign-in screen | Profile settings after sign-in |
| **09 Friends** | Friend requests and creating private or group chats | Existing conversations in 02 |
| **10 Call Panel** | Microphone, camera, screen sharing and hang-up controls | The phone button in 03 that starts a call |
| **11 My Settings** | Display name, bio, theme, desktop alerts and sign out | Server-wide settings in 02 |

### Inside 05: Message Composer

| Call it | Meaning |
| --- | --- |
| **05A Attachment Button** | The control for adding a file |
| **05B Text Input** | Where the cursor, draft and hint text appear |
| **05C Emoji Button** | The control that opens the emoji picker, not the picker itself |
| **05D GIF Button** | Choose a GIF from your computer, not an online search |
| **05E Send Button** | The visible send control, not the Enter key |

## Which file controls it?

| Number | React source | Styling to check first |
| --- | --- | --- |
| 01 | [ServerSidebar](frontend/src/components/Navigation.tsx) | `.rail` |
| 02 | [ChannelSidebar](frontend/src/components/Navigation.tsx) | `.sidebar`, `.channels`, `.channel` |
| 03 | [ChatHeader](frontend/src/components/ChatHeader.tsx) | `.chat > .bar` |
| 04 | [MessageHistory](frontend/src/components/MessageHistory.tsx) | `.history`, `.message`, `.actions` |
| 05, 05A-E | [MessageComposer](frontend/src/components/MessageComposer.tsx) | `.compose`, `.compose textarea` |
| 06 | [MemberList](frontend/src/components/MemberList.tsx) | `.members`, `.people` |
| 07 | [MyProfile](frontend/src/components/Navigation.tsx) | `.profile` |
| 08 | [Account](frontend/src/components/Account.tsx) | `.entry`, `.welcome`, `.account` |
| 09 | [Friends](frontend/src/components/Friends.tsx) | Friends dialog |
| 10 | [CallPanel](frontend/src/components/CallPanel.tsx) | `.call`, `.streams` |
| 11 | [MyProfile](frontend/src/components/Navigation.tsx) and [Preferences](frontend/src/components/Preferences.tsx) | Theme colors at the top of the stylesheet |

[The page](frontend/src/app/page.tsx) puts the parts together.
[Colors and layout](frontend/src/app/globals.css) and
[shared controls](frontend/src/components/Common.tsx) affect multiple screens.
For example, changing every text box could change sign-in as well as 05B.
Ask for a change scoped to 05B instead. For rules about who can send a
message, see the [project map](PROJECT_MAP.md).

## Copy this request

> On **[screen and device]**, change **[number or name]** from **[what I see]**
> to **[what I want]**. Keep **[nearby things]** unchanged. Tell me what you
> think I mean and wait for approval before editing.

Example: "In desktop channel chats, make **05B Text Input** taller so I can
see two lines before scrolling. Keep the buttons, direct messages and Enter
key behavior unchanged. Show me the plan first."

If you only know the location, try: "I circled the icon in this screenshot.
Tell me its name and what else uses it. **Don't edit anything.**"
