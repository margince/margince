SET LOCAL lock_timeout = '3s';

ALTER TABLE mail_draft DROP COLUMN IF EXISTS from_connection_id;
