-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_messages;
CREATE INDEX CONCURRENTLY activity_business_chat_messages ON activity (business_chat_link_id, thread_key, direction, occurred_at DESC)
    WHERE business_chat_link_id IS NOT NULL AND kind = 'message' AND archived_at IS NULL;

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_customer_keys;
CREATE INDEX CONCURRENTLY activity_business_chat_customer_keys ON activity USING gin (business_chat_customer_keys)
    WHERE business_chat_link_id IS NOT NULL AND kind = 'message' AND archived_at IS NULL;

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_tasks;
CREATE INDEX CONCURRENTLY activity_business_chat_tasks ON activity (business_chat_link_id, source_activity_id)
    WHERE business_chat_link_id IS NOT NULL AND kind = 'task' AND archived_at IS NULL;

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_connection;
CREATE INDEX CONCURRENTLY activity_business_chat_connection ON activity (business_chat_link_id)
    WHERE business_chat_link_id IS NOT NULL;

RESET lock_timeout;
