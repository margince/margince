-- pgmigrate:no-transaction
-- The accepted test is spelled as storekit.ProviderAcceptedSQL spells it, or the planner cannot use the index.
-- status = 'sent' alone implies it, so a worker of the release before is served too.
SET lock_timeout = '3s';

DROP INDEX CONCURRENTLY IF EXISTS comms_outbound_party_admission_next;
CREATE INDEX CONCURRENTLY comms_outbound_party_admission_next
    ON comms_outbound (activity_id, user_id)
    WHERE party_admission_pending
      AND sender_kind = 'user'
      AND (status = 'sent' OR status = 'parked' AND provider_message_id IS NOT NULL)
      AND channel_user_id IS NULL;

DROP INDEX CONCURRENTLY IF EXISTS idx_comms_outbound_addressed_next;
CREATE INDEX CONCURRENTLY idx_comms_outbound_addressed_next
    ON comms_outbound USING gin (comms_outbound_addressed(recipients, cc))
    WHERE sender_kind = 'user'
      AND (status = 'sent' OR status = 'parked' AND provider_message_id IS NOT NULL)
      AND user_id IS NOT NULL
      AND channel_user_id IS NULL;

RESET lock_timeout;
