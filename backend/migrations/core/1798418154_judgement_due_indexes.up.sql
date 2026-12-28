-- pgmigrate:no-transaction
DROP INDEX CONCURRENTLY IF EXISTS idx_activity_reply_basis;
CREATE INDEX CONCURRENTLY idx_activity_reply_basis ON activity (reply_settled_basis, occurred_at DESC, id)
 WHERE direction = 'inbound' AND kind IN ('email', 'message') AND restricted_at IS NULL AND hidden_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_standing_line_due;
CREATE INDEX CONCURRENTLY idx_standing_line_due ON standing_line (written_at, entity_type, entity_id);
