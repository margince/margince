-- An attempt stamps handover_at, and commits it, before it calls the provider.
-- A sender may cancel a delivery only while it is NULL: once set, the provider
-- may already hold the message, and only a retry can find out.
SET LOCAL lock_timeout = '3s';

ALTER TABLE comms_outbound ADD COLUMN IF NOT EXISTS handover_at timestamptz;
