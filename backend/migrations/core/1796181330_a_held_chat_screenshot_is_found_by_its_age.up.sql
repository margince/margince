-- pgmigrate:no-transaction
-- The retention sweep deletes chat screenshots held for a capture and never
-- filed. Without an index that statement reads every attachment each hour.
-- Only held screenshots are indexed, and there are few.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_attachment_held_chat;
CREATE INDEX CONCURRENTLY idx_attachment_held_chat ON attachment (created_at) WHERE source = 'chat_capture_held';

RESET lock_timeout;
