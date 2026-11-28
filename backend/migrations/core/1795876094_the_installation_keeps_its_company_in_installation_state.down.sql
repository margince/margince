SET LOCAL lock_timeout = '3s';

-- The workspace table still holds every fact these keys copy, so a rollback
-- only removes the key this migration added. The other three keys belong to
-- the migration that created them.
DELETE FROM installation_state WHERE key = 'installation_company';
