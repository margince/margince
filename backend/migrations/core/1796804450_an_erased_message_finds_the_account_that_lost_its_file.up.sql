-- pgmigrate:no-transaction
-- An activity delete clears capture_sync_state.last_failed_media_activity_id
-- through its key, so it finds the row by this index. Partial, because the
-- column is null on every account that lost no file. Dropped first, which on a
-- retry also clears an invalid index a failed build left.
DROP INDEX CONCURRENTLY IF EXISTS idx_capture_sync_state_last_failed_media_activity;
CREATE INDEX CONCURRENTLY idx_capture_sync_state_last_failed_media_activity
    ON capture_sync_state (last_failed_media_activity_id)
    WHERE last_failed_media_activity_id IS NOT NULL;
