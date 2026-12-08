-- pgmigrate:after-data-task core/1795851263_archived_claims_deleted
-- pgmigrate:no-transaction
-- Files a promise once per piece of evidence over every claim, once the task
-- has deleted the archived duplicates the partial index let stand. The next
-- migration drops that partial index with the archive mark.
DROP INDEX CONCURRENTLY IF EXISTS conversation_claim_evidence_key;
CREATE UNIQUE INDEX CONCURRENTLY conversation_claim_evidence_key ON conversation_claim (contact_id, source_activity_id, evidence_fingerprint);
