-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_alink_work_given_by;

RESET lock_timeout;
