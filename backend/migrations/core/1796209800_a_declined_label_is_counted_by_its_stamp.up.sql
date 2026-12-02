-- pgmigrate:no-transaction
-- The backfill preview counts the messages classify settled, and a declined
-- message is found by its decline stamp. Only stamped rows are indexed.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_activity_declined;
CREATE INDEX CONCURRENTLY idx_activity_declined ON activity (capture_label_declined_at) WHERE capture_label_declined_at IS NOT NULL;

RESET lock_timeout;
