-- pgmigrate:no-transaction
SET lock_timeout = '3s';

-- Archived messages stay in the index: a held message still opened the reply
-- window, so the reply finds its customer's other threads through it.
DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_customer_keys;
CREATE INDEX CONCURRENTLY activity_business_chat_customer_keys ON activity USING gin (business_chat_customer_keys)
    WHERE business_chat_link_id IS NOT NULL AND kind = 'message';

RESET lock_timeout;
