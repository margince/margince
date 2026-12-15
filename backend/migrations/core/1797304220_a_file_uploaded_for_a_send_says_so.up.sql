-- A file the composer stores for the message being written moves onto that
-- message once it is sent. A file added to a record's Documents stays there.
SET LOCAL lock_timeout = '3s';

ALTER TABLE attachment ADD COLUMN IF NOT EXISTS stored_for_send boolean NOT NULL DEFAULT false;
