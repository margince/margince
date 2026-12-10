SET LOCAL lock_timeout = '3s';

ALTER TABLE comms_outbound DROP COLUMN IF EXISTS handover_at;
