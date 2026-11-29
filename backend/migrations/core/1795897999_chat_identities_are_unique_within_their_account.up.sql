-- pgmigrate:no-transaction
SET lock_timeout = '3s';
DROP INDEX CONCURRENTLY IF EXISTS uq_contact_channel_identity;
RESET lock_timeout;
