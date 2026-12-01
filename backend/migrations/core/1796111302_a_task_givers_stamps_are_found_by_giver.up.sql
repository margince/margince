-- pgmigrate:no-transaction
-- A member who stops being live clears the stamps they gave. Without an index
-- that statement reads every link of the workspace. Only stamped links are
-- indexed, and there are few.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_alink_work_given_by;
CREATE INDEX CONCURRENTLY idx_alink_work_given_by ON activity_link (work_given_by) WHERE work_given_by IS NOT NULL;

RESET lock_timeout;
