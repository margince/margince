SET LOCAL lock_timeout = '3s';

ALTER TABLE web_form DROP COLUMN IF EXISTS notify_owner;
