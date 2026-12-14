-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_customer_keys;
CREATE INDEX CONCURRENTLY activity_business_chat_customer_keys ON activity USING gin (business_chat_customer_keys)
    WHERE business_chat_link_id IS NOT NULL AND kind = 'message' AND archived_at IS NULL;

RESET lock_timeout;
