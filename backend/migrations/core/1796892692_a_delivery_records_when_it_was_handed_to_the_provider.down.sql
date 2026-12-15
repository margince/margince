SET LOCAL lock_timeout = '3s';

-- NOT VALID: IMAP rows written since the up migration may carry inflight_at.
ALTER TABLE comms_outbound
    ADD CONSTRAINT comms_outbound_inflight_cannot_detect_prior_send
        CHECK (inflight_at IS NULL
               OR channel_user_id IS NOT NULL
               OR sender_kind = 'controller') NOT VALID;

ALTER TABLE comms_outbound DROP COLUMN IF EXISTS handover_at;
