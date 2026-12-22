-- pgmigrate:no-transaction
DROP INDEX CONCURRENTLY IF EXISTS idx_activity_held_negative_duration;
