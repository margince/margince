-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_tasks;
DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_customer_keys;
DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_messages;

DROP INDEX CONCURRENTLY IF EXISTS activity_business_chat_connection;

RESET lock_timeout;
