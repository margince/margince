-- pgmigrate:no-transaction
-- A stand-in's reads find the departed members they stand in for. Partial,
-- because almost every member has no stand-in. Dropped first, which on a retry
-- also clears an invalid index a failed build left.
SET lock_timeout = '3s';
DROP INDEX CONCURRENTLY IF EXISTS idx_app_user_mail_standin;
CREATE INDEX CONCURRENTLY idx_app_user_mail_standin
    ON app_user (mail_standin_user_id)
    WHERE mail_standin_user_id IS NOT NULL;
RESET lock_timeout;
