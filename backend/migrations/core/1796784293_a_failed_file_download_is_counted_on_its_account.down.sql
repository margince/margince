SET LOCAL lock_timeout = '3s';

DROP INDEX IF EXISTS idx_capture_sync_state_last_failed_media_activity;

ALTER TABLE capture_sync_state
    DROP COLUMN IF EXISTS last_failed_media_activity_id,
    DROP COLUMN IF EXISTS failed_media_since,
    DROP COLUMN IF EXISTS failed_media_downloads;
