-- pgmigrate:no-transaction
-- Partial, because hidden mail is the rare row and the hidden-mail list reads only those.
DROP INDEX CONCURRENTLY IF EXISTS idx_activity_hidden_thread;
CREATE INDEX CONCURRENTLY idx_activity_hidden_thread ON activity (thread_key) WHERE hidden_at IS NOT NULL;
