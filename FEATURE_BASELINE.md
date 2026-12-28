# ChaiM feature baseline

ChaiM replaced the Stoat fork and is expected to keep Stoat's features and
much of its look and feel. This list is the "must keep" record. Compare any
claim of "removed", "missing" or "restored" with this list, not with an earlier
ChaiM version.

Reference: Stoat web `7e46da7` and Stoat server `v0.16.5`, the versions the
original fork deployed.

## Rules

- Don't remove, hide, switch off by default or weaken a **Present** or
  **Partial** feature without the project owner's sign-off naming that feature.
- A Global Settings switch may turn a feature off for an installation. Removing
  the switch, the feature or its default state needs the same sign-off.
- Update a feature's status in the same change that adds, alters or removes it.
- **Missing** items are planned work. Don't describe ChaiM as feature-complete
  while any remain.

## Status

| Feature | Status | Notes |
| --- | --- | --- |
| Communities (formerly servers), channels, invitations, bans and restoring members, moderators | Present | |
| Friends, direct messages, group chats | Present | Groups hold 2-9 people; Stoat's site advertises up to 50. |
| File uploads, reactions, editing and deleting messages, emoji picker | Present | Four fixed reactions. |
| Replies | Present | One quoted message per reply, with a jump to the original. |
| Mentions | Present | `@nickname` for people in the conversation, highlighted, with a separate mention count. No role mentions. |
| Text formatting | Partial | Bold, italic, strikethrough, inline code, code blocks, quotes, spoilers and links. No headings, lists, tables or maths. |
| Pinned messages | Present | Owners and moderators pin in channels; anyone in a DM or group can pin. |
| Voice calls, camera, screen sharing | Present | |
| Unread counts, online/offline members, display names and basic themes | Present | |
| Home, Friends landing, Saved Notes and selected direct/group conversations | Partial | Home and Saved Notes exist, including private note storage. The Friends landing and richer Home activity are incomplete. |
| Stoat Community/server rail and Home/profile/status control | Partial | Home, presence, custom status and the profile control exist. Folder behavior and the complete account menu are incomplete. |
| Right-click/context menus for messages, channels, Communities and people | Partial | Message and channel menus exist; Community and people menus and report/navigation actions remain. |
| Community/server discovery | Partial | Owners can list a Community with a description; Home shows local discovery and joining works. Bot discovery and external directory embedding remain. |
| User, Client, Bots, Feedback and Advanced settings | Partial | Destinations exist with profile/status, client preferences, compact mode, feedback, reset/copy tools and an honest Bots placeholder. Sessions, bots, languages, voice preferences and full advanced controls remain. |
| Account switching and per-session/device controls | Missing | |
| Server folders, channel categories and collapsed navigation state | Missing | Channel categories are not implemented. |
| Notification levels, timed/server/channel mutes and mark-as-read actions | Missing | Unread counts exist, but Stoat's notification and read controls do not. |
| Roles and permissions | Partial | Owner, moderator and member only. No custom roles or per-channel permissions. |
| Community settings, audit logs, invites, bans and discovery controls | Partial | Invitations and ban restoration exist; discovery settings and content-audit workflows do not. |
| GIFs | Partial | Local upload only. No online trending/search picker. |
| Search | Partial | Loaded messages only; no full-history search or dedicated search sidebar. |
| Notifications | Partial | Open-tab desktop alerts only, with no Web Push/PWA notifications or mobile push. |
| Presence modes and custom status | Present | Online, idle, focus, do-not-disturb and invisible modes; custom status persists with the profile. Focus/DND notification behavior remains limited. |
| Profile pictures (including animated) and profile banners | Missing | |
| Profile backgrounds, pronouns and mutual-friends/groups profile views | Missing | |
| Community icons and banners, custom emoji, per-Community nickname or picture | Missing | |
| Channel categories | Missing | |
| Kicking, timeouts, slow mode, blocking and content reports | Missing | Bans exist for Communities. Stoat submits reports with stored snapshots. |
| Rich attachment views and website/media/text embeds | Partial | ChaiM links and displays uploaded files/images. It lacks a media viewer, spoiler viewer and rich website/media/text embeds. |
| Link previews, metadata/image proxying and online GIF search | Missing | |
| PWA/installable application, standalone mode and service-worker updates | Partial | The app manifest, install icon and cache/update service worker exist. Install/offline behavior still needs browser/device verification. |
| Email verification, password reset, two-factor sign-in | Missing | Nickname recovery exists instead. |
| Invite-only installation registration and account-invite management | Present | Admin/Account section managers can issue seven-day, one-use invitations. |
| CAPTCHA and comparable exposed-entry abuse controls | Missing | Authentication attempt limiting remains, but provider-backed registration challenge is absent. |
| Bots, webhooks | Missing | |
| External/object media storage and at-rest file encryption options | Missing | Files are stored by the current ChaiM backend; the old deployment used S3-compatible storage and encrypted object uploads. |
| Whitelabel application assets and instance branding | Missing | The old wrapper loaded a pinned assets submodule; custom assets were deployment preparation, not a complete self-hosted editor. |
| Stoat look and feel | Missing | The current interface was built separately and doesn't match Stoat. |
