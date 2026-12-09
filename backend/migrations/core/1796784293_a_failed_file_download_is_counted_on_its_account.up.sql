-- A file of a filed chat message that could not be downloaded is counted on
-- the account's one state row, with the message that last lost one, so the
-- account's row can say so.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state
    ADD COLUMN failed_media_downloads integer NOT NULL DEFAULT 0,
    ADD COLUMN failed_media_since timestamptz,
    ADD COLUMN last_failed_media_activity_id uuid REFERENCES activity(id) ON DELETE SET NULL;
