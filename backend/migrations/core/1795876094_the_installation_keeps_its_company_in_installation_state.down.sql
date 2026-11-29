SET LOCAL lock_timeout = '3s';

-- While the workspace table exists it holds every fact the key copies, so a
-- rollback only removes the keys this migration added. Once the custom migration
-- has dropped the table, the key is the only record of the company, and
-- removing it would lose the company; the custom migration's rollback
-- recreates the table from it first.
DO $$
BEGIN
    IF to_regclass('public.workspace') IS NOT NULL THEN
        DELETE FROM installation_state WHERE key IN ('installation_company', 'archived_workspaces');
    END IF;
END
$$;
