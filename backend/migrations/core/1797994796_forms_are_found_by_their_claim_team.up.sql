-- pgmigrate:no-transaction
SET lock_timeout = '3s';
-- Archiving a team looks up the forms that leave their leads to it.
DROP INDEX CONCURRENTLY IF EXISTS idx_web_form_claim_team;
CREATE INDEX CONCURRENTLY idx_web_form_claim_team ON web_form (claim_team_id) WHERE claim_team_id IS NOT NULL;
RESET lock_timeout;
