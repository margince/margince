-- pgmigrate:no-transaction
-- A company's activity clock and its reach count activity filed under an
-- archived deal too. An index that leaves out archived deals cannot serve that
-- lookup, so the walk read the whole deal table for each company on a page.
-- It is built again over every deal that names a company, which still serves
-- the reads that ask for live deals only.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS idx_deal_company;
CREATE INDEX CONCURRENTLY idx_deal_company ON deal (company_id) WHERE company_id IS NOT NULL;

RESET lock_timeout;
