-- pgmigrate:no-transaction
-- Home reads an owner's open deals with their stored standing. Partial, because
-- a won, lost or archived deal is never read that way. Dropped first, which on a
-- retry also clears an invalid index a failed build left.
DROP INDEX CONCURRENTLY IF EXISTS idx_deal_open_standing_by_owner;
CREATE INDEX CONCURRENTLY idx_deal_open_standing_by_owner
    ON deal (owner_id, standing_state)
    WHERE status = 'open' AND archived_at IS NULL;
