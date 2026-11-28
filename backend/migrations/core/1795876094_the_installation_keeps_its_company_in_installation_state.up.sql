SET LOCAL lock_timeout = '3s';

-- The workspace table held one row per company the installation ever had. The
-- installation holds one company for good, so its facts live in
-- installation_state. The custom migration 20261128212000 drops the table; it
-- cannot go here, because custom's earlier migrations still alter it and they
-- run after every core migration.
--
-- Two live rows cannot run today, so the upgrade stops instead of choosing
-- which company's audit rows, locks and sealed secrets survive. No row at all
-- is a database that has not been set up yet, and only archived rows is an
-- installation waiting for a setup claim; both write no company and upgrade.
--
-- The copy runs only while the table exists. After the custom migration has
-- dropped it, the facts are already in installation_state, so replaying this
-- migration has nothing left to copy.
DO $$
BEGIN
    IF to_regclass('public.workspace') IS NULL THEN
        RETURN;
    END IF;

    -- No writer may add or change a row between the check and the copy.
    LOCK TABLE workspace IN ACCESS EXCLUSIVE MODE;

    IF (SELECT count(*) FROM workspace WHERE archived_at IS NULL) > 1 THEN
        RAISE EXCEPTION 'more than one live workspace: archive all but one before upgrading';
    END IF;

    INSERT INTO installation_state (key, value)
    SELECT 'installation_company', jsonb_build_object('id', id, 'created_at', created_at)
      FROM workspace
     WHERE archived_at IS NULL
    ON CONFLICT (key) DO NOTHING;

    -- These were copied when the keys first existed. A company archived since
    -- then must still be counted, and an earlier trial start must still win.
    INSERT INTO installation_state (key, value)
    SELECT 'stored_key_workspace', jsonb_build_object('id', id)
      FROM workspace
     WHERE archived_at IS NULL
    ON CONFLICT (key) DO NOTHING;

    INSERT INTO installation_state (key, value)
    SELECT 'installation_trial', jsonb_build_object('started_at', min(created_at))
      FROM workspace
    HAVING count(*) > 0
    ON CONFLICT (key) DO UPDATE
       SET value = jsonb_build_object('started_at', least(
               (installation_state.value->>'started_at')::timestamptz,
               (EXCLUDED.value->>'started_at')::timestamptz)),
           updated_at = now();

    INSERT INTO installation_state (key, value)
    SELECT 'archived_predecessor', jsonb_build_object('archived_companies', count(*))
      FROM workspace
     WHERE archived_at IS NOT NULL
    HAVING count(*) > 0
    ON CONFLICT (key) DO UPDATE
       SET value = jsonb_build_object('archived_companies', greatest(
               (installation_state.value->>'archived_companies')::int,
               (EXCLUDED.value->>'archived_companies')::int)),
           updated_at = now();

    -- The archived rows go as one list, so a rollback restores them with their
    -- real ids and dates.
    INSERT INTO installation_state (key, value)
    SELECT 'archived_workspaces', jsonb_build_object('rows', jsonb_agg(
               jsonb_build_object('id', id, 'created_at', created_at, 'archived_at', archived_at)
               ORDER BY created_at, id))
      FROM workspace
     WHERE archived_at IS NOT NULL
    HAVING count(*) > 0
    ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = now();
END
$$;
