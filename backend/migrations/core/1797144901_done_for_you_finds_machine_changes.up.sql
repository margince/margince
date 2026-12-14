-- pgmigrate:no-transaction
-- Home's "Done for you" reads the machine changes of a window, one read for each
-- record type. Machine rows are a small share of audit_log, but the entity index
-- reads every row of the window and throws the human ones away. This index holds
-- only the rows a machine wrote, so each read walks just those. Dropped first,
-- which on a retry also clears an invalid index a failed build left.
DROP INDEX CONCURRENTLY IF EXISTS idx_audit_machine_changes;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_audit_machine_changes
    ON audit_log (entity_type, occurred_at DESC, id DESC)
    WHERE actor_type IN ('agent', 'system', 'connector');
