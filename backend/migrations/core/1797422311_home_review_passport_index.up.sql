-- pgmigrate:no-transaction
-- Deleting a passport finds its Home reviews without reading the whole table.
SET lock_timeout = '3s';
DROP INDEX CONCURRENTLY IF EXISTS home_review_passport_idx;
CREATE INDEX CONCURRENTLY home_review_passport_idx ON home_review (passport_id);
RESET lock_timeout;
