-- pgmigrate:no-transaction
-- Each index is built again with the status test alone before its replacement goes.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS comms_outbound_party_admission;
CREATE INDEX CONCURRENTLY comms_outbound_party_admission
    ON comms_outbound (activity_id, user_id)
    WHERE party_admission_pending
      AND status = 'sent'
      AND sender_kind = 'user'
      AND channel_user_id IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS comms_outbound_party_admission_next;

DROP INDEX CONCURRENTLY IF EXISTS idx_comms_outbound_addressed;
CREATE INDEX CONCURRENTLY idx_comms_outbound_addressed
    ON comms_outbound USING gin (comms_outbound_addressed(recipients, cc))
    WHERE sender_kind = 'user'
      AND status = 'sent'
      AND user_id IS NOT NULL
      AND channel_user_id IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS idx_comms_outbound_addressed_next;

RESET lock_timeout;
