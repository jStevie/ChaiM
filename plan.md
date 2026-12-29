# Full Stoat parity plan

## Why this work is needed

ChaiM is an independent React/Next.js and Go application, but several Stoat
features and familiar interface surfaces were never ported. ChaiM must adapt
Stoat's feature set rather than replace it with a reduced independent design.

The preserved local `origin` branch is the old Stoat deployment wrapper. It
pins Stoat server version `v0.16.5` and web version `7e46da7`, but it contains
configuration, migration scripts and a whitelabel-assets submodule rather than
the web or server source itself. The next parity audit must therefore verify
the pinned deployments, not treat the wrapper as the complete product.

## What the origin branch adds to the gap list

The existing `FEATURE_BASELINE.md` already records many chat and social gaps.
The origin branch also confirms these missing or incomplete surfaces:

- Invite-only installation registration and management of account invites.
- CAPTCHA or equivalent abuse controls for registration and other exposed
  entry points.
- PWA/installable-client behavior close to the native Stoat experience.
- Web and mobile push notifications; the old deployment expected VAPID and
  Apple/Google notification configuration, while ChaiM currently has desktop
  alerts only.
- The complete GIF picker backed by an optional online provider.
- Metadata/image proxy behavior for safe link and embed previews.
- Whitelabel application assets and instance branding.
- Separate managed avatars, profile backgrounds/banners, Community icons and
  banners, and custom emoji assets, including animated formats where
  supported.
- Optional external/object-storage media support and encrypted media storage
  comparable to the old file-server setup.
- Saved Notes, unread conversation shortcuts, server folders and navigation
  state, all part of the pinned web client's Home and rail.
- Session/device management, account switching, notification levels, timed
  mutes and mark-as-read actions.
- Rich profile views with pronouns and mutual friends/groups; role icons,
  colors, ordering and hoisting; and server audit/reporting workflows.
- Client appearance, voice/video, language and notification preferences;
  compact mode, advanced controls and feedback destinations.
- Attachment viewers and website, image, video, audio and text embeds.
- Slow mode, message reports, member timeouts and the complete user/message/
  channel/server context-menu action set.
- The full Stoat settings/navigation experience named below, which the
  wrapper alone cannot enumerate in full.

These are in addition to the existing Missing and Partial entries: complete
text formatting, richer roles and permissions, full-history search, larger
groups, Community discovery, channel categories, blocking, kicking, profile
customization, custom Community identity, bots, webhooks, email verification,
password reset and two-factor sign-in.

## Required look-and-feel surfaces

The next UI audit and implementation must include, at minimum:

- The home destination and home icon.
- Saved Notes and Home/Friends/direct/group conversation shortcuts.
- The Community/server rail and a profile control beneath it.
- Server folders and persisted expanded/collapsed navigation state.
- Opening that profile control to set presence/custom status.
- Stoat's right-click/context menus for messages, channels, Communities and
  people, with the same useful actions rather than only hover buttons.
- A real Community/server discovery experience, not only a list of top-level
  channels.
- User Settings and Client Settings, not a single small account modal.
- Session/device, account-switching, language, voice/video, notification,
  appearance and advanced client controls.
- Bots, Feedback and Advanced settings destinations.
- The remaining visual and interaction patterns found in the pinned web build:
  navigation density, member/profile presentation, message actions, modals,
  typography, spacing, responsive behavior and recognizable icon language.

## Stoat UX target

Use the [feature baseline UX profile](FEATURE_BASELINE.md#stoat-ux-profile) as
the acceptance target for every interface release. The target is:

- A compact, dark-first, application-like chat layout, not a marketing site or
  generic dashboard.
- Four persistent layers: Home/Community rail, conversation sidebar, central
  conversation and an optional member/search/pins panel.
- Home and the current-user/profile control at the top of the rail, followed by
  Communities/folders and discovery/create/join controls.
- Home navigation for Friends, Saved Notes and direct/group conversations;
  Community navigation for its categorized channels.
- A continuous, readable message stream with an anchored composer. Ordinary
  messages are not independent rounded cards.
- Context menus for messages, channels, Communities and people, with only
  actions allowed by the current role and state.
- Distinct visual states for selected, unread, mentioned, muted, presence and
  notification behavior.
- Rich profile and member surfaces with avatar, presence, status, bio, pronouns,
  background/banner and contextual relationship/moderation actions.
- Separate User, Client, Bots, Feedback, Advanced, Community and Global Settings
  destinations.
- Mobile rail/sidebar/panel drawers that preserve the hierarchy rather than
  replacing it with unrelated pages.

Visual styling alone does not satisfy this target. Each restored interaction
must also implement permissions, persistence, live updates, storage/export,
keyboard behavior and clear failures.

## Release plan

1. **Complete the parity inventory**
   - Audit the exact pinned Stoat web build and server version against
     `FEATURE_BASELINE.md`.
   - Record feature behavior and UI surfaces separately, because a visible
     control is not proof that the backend behavior exists.
   - Update `FEATURE_BASELINE.md`, `COMPONENT_MAP.md` and `PROJECT_MAP.md`.
   - Audit result: the pinned web `7e46da7` and server `v0.16.5` confirmed
     the complete Home/rail and settings hierarchy, Saved Notes, folders,
     statuses, sessions, notification/read menus, full search/menus, media
     embeds/viewers, profile/role/moderation controls, PWA/push, bots/webhooks,
     GIF/link services, reports, CAPTCHA, invites and account security flows.
2. **Restore the familiar shell and personal controls**
   - Home, Saved Notes, discovery and the navigation rail.
   - Server folders, notification levels, mutes and read actions.
   - Profile, presence, custom status, avatars and backgrounds.
   - Sessions, account switching and client preferences.
   - User, Client, Feedback and Advanced settings.
   - Reusable right-click menus.
   - Started: Home, Saved Notes, rail profile/status, persistent presence/custom
     status, message/channel/Community/person menus, settings destinations,
     compact mode, advanced copy/reset actions and PWA manifest/service worker.
     The shared shell now uses the dark-first rail/sidebar/chat/panel model,
     Home conversation navigation, attached search/pins panels and a vertical
     personal-settings layout.
   - Remaining: complete Community/person menu action coverage, full settings
     contents, sessions, account switching, notification preferences, folders
     and richer profile UI.
3. **Restore Community and chat parity**
   - Invite-only entry and Community discovery.
   - Categories, richer roles/permissions, blocking, kicking, timeouts,
     slow mode, reports and audit workflows.
   - Community identity/media, custom emoji and full message formatting.
   - Attachment viewers, rich embeds and dedicated search results.
   - Full-history search, larger groups and notification controls.
   - Started: self-hosted Community discovery with owner listing and one-click
     join.
4. **Restore bots and integrations**
   - Bot accounts, tokens, webhooks and their management pages.
   - Online GIF search and metadata/link preview proxying.
   - Feedback delivery and optional provider configuration.
5. **Restore client and media parity**
   - PWA/installable behavior and web/mobile push.
   - Responsive Stoat-style presentation and whitelabel assets.
   - External/object media storage and encryption options.
6. **Restore account security and abuse controls**
   - CAPTCHA, email verification, password reset and two-factor sign-in.
   - Keep current nickname registration and recovery compatible.
   - Started: invite-only installation registration with one-use, expiring
     account invitation codes and an operator settings page.
7. **Verify and document each release**
   - Add focused backend, migration and frontend/browser tests.
   - Rebuild only the isolated `chaim-check` project for manual checks.
   - Update the maps and user/operator guides in the same change.
   - Check the release against the UX profile at desktop and mobile widths,
     not only against unit/API behavior.
   - The first shared-shell release passed isolated desktop/mobile browser
     checks for the dark four-layer Home rail, mobile drawer, attached
     search/pins panel, contextual menus and split personal settings.

## What stays the same

- ChaiM remains a React/Next.js interface with a Go backend.
- SQLite stays usable by default; PostgreSQL/Supabase remains optional.
- Existing accounts, Communities, channels, messages and backups are preserved.
- Present features are not removed or weakened to imitate a missing layout.
- The legacy root Compose deployment is not started or modified.
- Provider credentials stay optional and local; no secrets enter source code.

## Files and why

- `FEATURE_BASELINE.md`, `COMPONENT_MAP.md`, `PROJECT_MAP.md`, `README.md`,
  `TESTING_INSTRUCTIONS.md` and `Guides.md`: parity inventory and user/operator
  instructions.
- `frontend/src/components`, `frontend/src/app`, `frontend/src/lib/chat.ts`
  and `frontend/src/app/globals.css`: shell, settings, discovery, menus,
  profile/status, moderation, PWA and integrations UI.
- `backend` feature handlers, state, schemas, migrations and tests: persistent
  behavior, permissions, media, notifications, integrations and account
  security.
- `infrastructure` and `.env.example` only where an optional service or provider
  is genuinely required.

Any additional file or shared behavior must be named and approved before it is
changed.

## Possible side effects

- Several database upgrades will be necessary. SQLite can migrate itself, while
  existing PostgreSQL/Supabase databases need administrator-applied scripts.
- Push, GIF, email, bot/webhook and external media providers may require
  explicit optional credentials and operator choices.
- PWA, notification and media changes may require browser permission or
  service-worker updates.
- The shell and settings layout will change substantially while stored
  conversations and existing access rules remain compatible.
- Full parity is a multi-release project; no single patch can safely complete
  every item.

## How each release is checked

- Existing and focused new Go tests, frontend typecheck and production build.
- Upgrade tests against the previous SQLite and PostgreSQL schemas.
- Isolated `chaim-check` browser and manual tests at desktop and mobile widths.
- Permission checks through direct API requests, not only hidden buttons.
- No personal database, hosted Supabase project or legacy Stoat service is used.

## Guardrail

This plan is additive. It does not make a feature Present until its behavior is
verified. A visual restoration is not complete while the underlying action,
permission, persistence, live update, storage/export and error path is missing.
