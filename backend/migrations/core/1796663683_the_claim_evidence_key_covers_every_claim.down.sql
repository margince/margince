-- pgmigrate:no-transaction
DROP INDEX CONCURRENTLY IF EXISTS conversation_claim_evidence_ux;
CREATE UNIQUE INDEX CONCURRENTLY conversation_claim_evidence_ux ON conversation_claim (contact_id, source_activity_id, evidence_fingerprint) WHERE archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS conversation_claim_evidence_key;
