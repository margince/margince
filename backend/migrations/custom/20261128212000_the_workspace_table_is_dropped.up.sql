SET LOCAL lock_timeout = '3s';

-- Last step of one company per installation: every fact the workspace table
-- held now lives in installation_state (core 1795876094 copied the company id
-- and the archived rows, earlier core migrations the stored-key id, the trial
-- start and the archived count). Nothing points a foreign key at the table, and
-- no code reads it.
--
-- Custom, not core, because custom's own earlier migrations still alter this
-- table and run after every core migration, so a core drop would break a fresh
-- database.
--
-- The drop happens only after the copy is checked under a lock, so a row that
-- was never copied is refused instead of lost.
DO $$
DECLARE
    company text;
    archived int;
    listed int;
BEGIN
    IF to_regclass('public.workspace') IS NULL THEN
        RETURN;
    END IF;
    LOCK TABLE workspace IN ACCESS EXCLUSIVE MODE;

    SELECT value->>'id' INTO company FROM installation_state WHERE key = 'installation_company';
    IF EXISTS (SELECT 1 FROM workspace WHERE archived_at IS NULL AND (company IS NULL OR id::text <> company)) THEN
        RAISE EXCEPTION 'the workspace table holds a live company that installation_state does not name (installation_company is %): run the core migrations first, and do not drop the table', coalesce(company, 'missing');
    END IF;

    SELECT count(*) INTO archived FROM workspace WHERE archived_at IS NOT NULL;
    SELECT coalesce(jsonb_array_length(value->'rows'), 0) INTO listed
      FROM installation_state WHERE key = 'archived_workspaces';
    IF archived > coalesce(listed, 0) THEN
        RAISE EXCEPTION 'the workspace table holds % archived rows but installation_state lists %: run the core migrations first, and do not drop the table', archived, coalesce(listed, 0);
    END IF;
END
$$;

DROP TABLE IF EXISTS workspace;
