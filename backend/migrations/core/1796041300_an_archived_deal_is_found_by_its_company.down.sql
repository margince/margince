-- pgmigrate:no-transaction
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_deal_company;
CREATE INDEX CONCURRENTLY idx_deal_company ON deal (company_id) WHERE company_id IS NOT NULL AND archived_at IS NULL;

RESET lock_timeout;
