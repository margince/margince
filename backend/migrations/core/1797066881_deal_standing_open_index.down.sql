-- pgmigrate:no-transaction
DROP INDEX CONCURRENTLY IF EXISTS idx_deal_open_standing_by_owner;
DROP INDEX CONCURRENTLY IF EXISTS idx_deal_standing_boundary;
