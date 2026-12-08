SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_backfill DROP COLUMN IF EXISTS folders;
