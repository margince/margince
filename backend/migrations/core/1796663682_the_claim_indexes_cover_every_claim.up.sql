-- pgmigrate:no-transaction
-- The claim readers no longer filter on archived_at, so the contact and task
-- indexes are rebuilt without that predicate. Each is dropped first, which on a
-- retry also clears an invalid index a failed build left. The widened contact
-- index covers the plain one on contact_id, so that one goes.
DROP INDEX CONCURRENTLY IF EXISTS conversation_claim_contact_ix;
CREATE INDEX CONCURRENTLY conversation_claim_contact_ix ON conversation_claim (contact_id, kind);
DROP INDEX CONCURRENTLY IF EXISTS conversation_claim_task_ix;
CREATE INDEX CONCURRENTLY conversation_claim_task_ix ON conversation_claim (task_activity_id) WHERE task_activity_id IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_conversation_claim_contact;
