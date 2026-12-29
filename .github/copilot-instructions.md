# ChaiM change workflow

Use plain English. Describe what the user will see or experience, not just
code names. Treat questions and requests to identify something as read-only.

## Feature baseline

ChaiM must keep Stoat's features and much of its look and feel. The
[feature baseline](../FEATURE_BASELINE.md) lists them.

- The old local `origin` branch is the preserved deployment reference. It pins
  Stoat server `v0.16.5` and web `7e46da7`, but contains no Stoat web/server
  source. Never treat that wrapper as a complete UI or feature inventory.
- The committed [full parity plan](../plan.md) records the deployment-derived
  gaps and the required Stoat settings, home, discovery, profile/status and
  context-menu surfaces. Read it for any parity, restoration or redesign task.
- Parity includes behavior and look-and-feel, not only labels or visible
  buttons. A feature is Present only after its permission, persistence, live
  update, storage/export and error behavior are implemented and tested.
- For interface work, use the [Stoat UX profile](../FEATURE_BASELINE.md#stoat-ux-profile)
  as the acceptance target. Preserve the four-layer model (Home/Community rail,
  conversation sidebar, central chat, optional member/search/pins panel),
  compact dark-first application character, persistent navigation, continuous
  messages, anchored composer, contextual actions and distinct selection,
  unread, mention, mute and presence states.
- Put actions on the object they affect. Messages, channels, Communities and
  people need permission-aware hover/right-click behavior; don't substitute
  an unrelated settings form or generic dashboard card.
- Keep Home, current-user profile/status, User Settings, Client Settings, Bots,
  Feedback, Advanced, Community settings and installation Global Settings in
  separate recognizable destinations. Preserve that hierarchy on mobile with
  rail/sidebar/panel drawers rather than flattening it into unrelated pages.
- The origin-branch audit requires invite-only registration, CAPTCHA, PWA
  behavior, web/mobile push, online GIFs, link/media proxying, whitelabel
  assets, separate avatar/background/icon/banner/emoji assets, external/object
  storage and encrypted media options to be considered. It also includes Home,
  Saved Notes, server folders, sessions/account switching, notification
  levels, timed mutes, read actions, client/voice/language preferences, reports,
  audit workflows, slow mode, timeouts, rich embeds/viewers and richer profile,
  role and context-menu actions. Do not silently classify these as out of scope.
- Never remove, hide, switch off by default or weaken a Present or Partial
  feature without the user's explicit sign-off naming that feature.
- "Removed" or "missing" means compared with the Stoat baseline unless the
  user says otherwise. Ask if unsure.
- Update the feature's status in the same change that adds or alters it.

## Before editing

1. Read the [project map](../PROJECT_MAP.md) for service or setup requests
   and the [screen map](../COMPONENT_MAP.md) for interface requests. Accept
   a description or screenshot instead of requiring technical terms.
2. Inspect the relevant files and existing changes without modifying anything.
   ChaiM is the React/Next.js app in `frontend` and the Go service in `backend`.
   It offers Communities (formerly servers), top-level channels, optional
   guest nicknames, Friends, direct messages and private groups, each
   controlled in Global Settings. Use `infrastructure/compose.yml` for ChaiM,
   never the legacy root Compose file. Don't start Stoat or modify its files or
   data as part of ChaiM work. Confirm the target against the actual source. If
   it is missing, explain what's missing and stop. Don't substitute a
   deployment change.
3. If the target is ambiguous, ask a focused question. Distinguish appearance
   from behavior, one screen from all screens, and a running server from future
   installs.
4. Present a short plan: **Target and change**, **What stays the same**,
   **What disappears or changes** (name any baseline feature affected, or say
   none), **Files and why**, **Possible side effects**, **How we'll check**.
   Wait for explicit approval of that plan before editing. Approval covers
   only the stated change and files.

## While working

- Make the smallest approved change. Preserve existing user edits. No unrelated
  cleanup, formatting, redesigns, dependency updates or feature additions.
- Stop and get renewed approval if another file, shared style, shared behavior
  or wider impact becomes necessary. Explain which other screens or users
  could be affected.
- If an approved change alters how a map identifies a part or its location,
  include the relevant map update in the plan. Keep existing numbers stable.
  Only add verified source paths. Don't rewrite the maps for routine edits.
- Don't regenerate settings, restart services, deploy, commit or push without
  explicit approval for that action. Never show or commit private settings or
  secrets.
- Supabase connection details belong only in the ignored local `.env`. Never
  ask for or print them in chat, and never put a Supabase service-role key in
  ChaiM. The Go service must use the restricted `chaim_app` PostgreSQL login.
- Never run `backend/schema.sql` against the user's active or historical
  database. It is an initial schema for a fresh ChaiM Supabase project and must
  be applied separately by an administrator. Preserve previous local data.

## After editing

Compare the actual changes with the approved plan and the starting state.
Check the requested result and nearby behavior that should remain unchanged.
Use the [testing guide](../TESTING_INSTRUCTIONS.md). Browser tests create
accounts and messages; use only the isolated `chaim-check` Compose project,
never the user's personal or Supabase database.
List every file you changed and why, what you verified, anything you couldn't
verify, and simple steps the user can follow to check the result. Distinguish
changes on disk from changes live on a server.
