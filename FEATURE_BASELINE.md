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
- Stoat parity includes look, feel and interaction behavior, not only feature
  names. Interface work is compared with the **Stoat UX profile** below.

## Stoat UX profile

Stoat is a dense, familiar community chat application, not a generic
messaging dashboard or a collection of unrelated cards. Content stays central,
navigation stays persistent, and actions stay close to the object they affect.
The reference is the pinned web build `7e46da7`.

### Layout

- Use four clear layers: a narrow Home/Community rail, a conversation sidebar,
  the central conversation, and an optional member/search/pins panel.
- Home is first in the rail. The current user's profile/status control is
  directly below it, followed by Community shortcuts, folders and discovery or
  create/join actions.
- Home contains Friends, Saved Notes and direct/group conversations. Selecting
  a Community replaces that navigation with its banner/name, categorized
  channels and Community-specific controls.
- The member, search and pins panels attach to the conversation as side panels;
  they are not separate destinations.
- Keep the composer anchored to the bottom and the message stream continuous.
  Do not turn ordinary messages into isolated dashboard cards.

### Visual character

- Dark and charcoal first, with layered dark surfaces that distinguish the rail,
  sidebar, conversation and secondary panels.
- Compact but readable. Favor clear spacing and small controls over oversized
  cards, promotional layout or decorative content.
- Restrained color. Use color mainly for identity, status, selection, unread
  and mention counts, and destructive actions.
- Round avatars, menus and controls purposefully, without making every region
  a rounded card.
- Keep typography, spacing, icons, hover/focus states and animation consistent.
  The result should feel like a fast desktop application.

### Interaction model

- Common message actions are available on hover and through right-click.
- Messages, channels, Communities and people have context-sensitive right-click
  menus with only the actions the user is allowed to perform.
- Search, pins, replies and member details preserve the conversation context.
- Personal settings, Community/server settings and installation-wide Global
  Settings remain separate.
- Presence, mute, focus, DND, unread and mentioned states affect behavior as
  well as appearance.
- Mobile preserves the same hierarchy by turning rails and side panels into
  overlays or drawers. It does not flatten the model into unrelated pages.

### Identity and settings

- Profiles expose avatar, display name, identity, presence, custom status, bio,
  pronouns and background/banner.
- The current-user control is the fast path for presence, custom status,
  settings and account/session actions.
- Personal settings use distinct User and Client destinations. Client settings
  include voice/video, appearance, notifications, language and desktop options.
  Bots, Feedback and Advanced remain discoverable destinations.
- Moderation is contextual. Permitted users see role, timeout, kick, ban, report,
  block and other member actions where the person is displayed.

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
| Stoat layout, density, visual character and interaction model | Partial | The charcoal-first four-layer shell, Home conversation sidebar, status rail, attached search/pins panels and separate personal settings destinations exist. Categories/folders, complete Community/person menus and a full Stoat member/profile panel remain. |
