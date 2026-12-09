-- pgmigrate:after-data-task core/1795851263_archived_claims_deleted
-- No claim is archived once the task has run, and conversation_claim_evidence_key
-- now holds the one-claim-per-evidence rule over every row.
SET LOCAL lock_timeout = '3s';

DROP INDEX IF EXISTS conversation_claim_evidence_ux;
ALTER TABLE conversation_claim DROP COLUMN archived_at;
