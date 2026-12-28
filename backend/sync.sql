-- Run once as the administrator after schema.sql, only on an empty export target.
BEGIN;

CREATE TABLE public.chaim_sync (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    source text NOT NULL DEFAULT '',
    checkpoint text NOT NULL DEFAULT '',
    changed boolean NOT NULL DEFAULT false,
    exported_at timestamptz
);
INSERT INTO public.chaim_sync DEFAULT VALUES;
ALTER TABLE public.chaim_sync ENABLE ROW LEVEL SECURITY;
CREATE POLICY chaim_app_sync ON public.chaim_sync TO chaim_app USING (true) WITH CHECK (true);
GRANT SELECT,UPDATE(source,checkpoint,changed,exported_at) ON public.chaim_sync TO chaim_app;

-- The exporter locks the marker and clears this flag in the same transaction
-- as its writes. Changes committed by anyone else leave the flag set.
CREATE FUNCTION public.chaim_mark_changed() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
BEGIN
    UPDATE public.chaim_sync SET changed=true WHERE NOT changed;
    RETURN NULL;
END;
$$;
REVOKE ALL ON FUNCTION public.chaim_mark_changed() FROM PUBLIC;

DO $$
DECLARE
    relation text;
    populated boolean;
BEGIN
    FOREACH relation IN ARRAY ARRAY['users','registered_nicknames','sessions','nickname_claims',
        'communities','community_members','friendships','channels','channel_members','messages','attachments','reactions','reads']
    LOOP
        EXECUTE format('LOCK TABLE public.%I IN SHARE ROW EXCLUSIVE MODE', relation);
        EXECUTE format('SELECT EXISTS(SELECT 1 FROM public.%I)', relation) INTO populated;
        IF populated THEN
            RAISE EXCEPTION 'ChaiM export requires empty tables. No changes were applied.';
        END IF;
        EXECUTE format('CREATE TRIGGER chaim_changed AFTER INSERT OR UPDATE OR DELETE OR TRUNCATE
            ON public.%I FOR EACH STATEMENT EXECUTE FUNCTION public.chaim_mark_changed()', relation);
    END LOOP;
END;
$$;

CREATE TRIGGER chaim_advance_ids AFTER UPDATE OF checkpoint ON public.chaim_sync
    FOR EACH STATEMENT EXECUTE FUNCTION public.chaim_advance_ids();

COMMIT;
