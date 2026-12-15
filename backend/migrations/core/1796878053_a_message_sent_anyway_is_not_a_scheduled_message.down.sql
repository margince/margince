SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send DROP COLUMN IF EXISTS born_held;
