-- An attempt stamps handover_at, and commits it, before it calls the provider.
-- A sender may cancel a delivery only while it is NULL: once set, the provider
-- may already hold the message, and only a retry can find out.
SET LOCAL lock_timeout = '3s';

ALTER TABLE comms_outbound ADD COLUMN IF NOT EXISTS handover_at timestamptz;

-- Whether a retry can detect a prior send belongs to the connector, not the row:
-- an IMAP mailbox needs inflight_at on a user mail row, and this check refused it.
ALTER TABLE comms_outbound DROP CONSTRAINT IF EXISTS comms_outbound_inflight_cannot_detect_prior_send;
