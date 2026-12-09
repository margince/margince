-- pgmigrate:no-transaction
DROP INDEX CONCURRENTLY IF EXISTS idx_capture_sync_state_last_failed_media_activity;
