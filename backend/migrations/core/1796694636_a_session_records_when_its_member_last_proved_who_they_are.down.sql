SET LOCAL lock_timeout = '3s';

ALTER TABLE session DROP COLUMN proved_at;
