-- Apply once as administrator to an existing ChaiM PostgreSQL database
-- (primary or export destination) created with an earlier schema.sql.
-- Safe to run again. Never run schema.sql on an existing database.

-- Replies, mentions and pinned messages.
ALTER TABLE public.messages ADD COLUMN IF NOT EXISTS reply_to bigint;
ALTER TABLE public.messages ADD COLUMN IF NOT EXISTS mentions text NOT NULL DEFAULT '';
ALTER TABLE public.messages ADD COLUMN IF NOT EXISTS pinned boolean NOT NULL DEFAULT false;
CREATE INDEX IF NOT EXISTS pinned_messages ON public.messages(channel_id) WHERE pinned;

-- Presence and custom status.
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS presence text NOT NULL DEFAULT 'online';
ALTER TABLE public.users ADD COLUMN IF NOT EXISTS status text NOT NULL DEFAULT '';
ALTER TABLE public.users DROP CONSTRAINT IF EXISTS users_presence_check;
ALTER TABLE public.users ADD CONSTRAINT users_presence_check
    CHECK (presence IN ('online','idle','focus','dnd','invisible'));
GRANT INSERT(presence,status),UPDATE(presence,status) ON public.users TO chaim_app;

-- Self-hosted Community discovery.
ALTER TABLE public.communities ADD COLUMN IF NOT EXISTS description text NOT NULL DEFAULT '';
ALTER TABLE public.communities ADD COLUMN IF NOT EXISTS listed boolean NOT NULL DEFAULT false;
GRANT INSERT(description,listed),UPDATE(description,listed) ON public.communities TO chaim_app;

-- Invite-only installation registration.
CREATE TABLE IF NOT EXISTS public.account_invites (
    code text PRIMARY KEY,
    created_by bigint NOT NULL REFERENCES public.users ON DELETE CASCADE,
    used_by bigint REFERENCES public.users ON DELETE SET NULL,
    expires timestamptz NOT NULL,
    created timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS account_invites_expiry ON public.account_invites(expires);
GRANT SELECT,INSERT,UPDATE,DELETE ON public.account_invites TO chaim_app;
