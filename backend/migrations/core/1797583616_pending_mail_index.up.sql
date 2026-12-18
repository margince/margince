-- pgmigrate:no-transaction
SET lock_timeout = '3s';
DROP INDEX CONCURRENTLY IF EXISTS capture_import_mail_due;
CREATE INDEX CONCURRENTLY capture_import_mail_due ON capture_import(mail_due_at,user_id)
    WHERE mail_due_at IS NOT NULL;
RESET lock_timeout;
