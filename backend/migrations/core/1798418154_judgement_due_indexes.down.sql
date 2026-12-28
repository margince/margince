-- pgmigrate:no-transaction
DROP INDEX CONCURRENTLY IF EXISTS idx_standing_line_due;
DROP INDEX CONCURRENTLY IF EXISTS idx_activity_reply_basis;
