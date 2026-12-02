-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_attachment_held_chat;

RESET lock_timeout;
