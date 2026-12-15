-- The mailbox the author chose to send from, so a reopened draft goes out the
-- way it was written. NULL is the automatic choice. No foreign key: the store
-- checks it on every read and save, and drops one its author can no longer send from.
SET LOCAL lock_timeout = '3s';

ALTER TABLE mail_draft ADD COLUMN IF NOT EXISTS from_connection_id uuid;
