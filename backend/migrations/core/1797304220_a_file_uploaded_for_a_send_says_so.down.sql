SET LOCAL lock_timeout = '3s';

ALTER TABLE attachment DROP COLUMN IF EXISTS stored_for_send;
