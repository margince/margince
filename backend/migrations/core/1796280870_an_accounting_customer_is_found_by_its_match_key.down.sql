-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_finance_external_customer_match_key;

RESET lock_timeout;
