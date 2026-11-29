-- pgmigrate:no-transaction
SET lock_timeout = '3s';
DROP INDEX CONCURRENTLY IF EXISTS uq_contact_channel_identity;
CREATE UNIQUE INDEX CONCURRENTLY uq_contact_channel_identity ON contact_channel_identity (provider, channel_user_id) WHERE archived_at IS NULL;
RESET lock_timeout;
