-- 1798130000: mail_decision_layers.
SET LOCAL lock_timeout = '2s';

-- Null when the decision was stored before this was recorded, or is a person's own choice.
ALTER TABLE activity_mail_assessment
    ADD COLUMN configuration varchar(64) CHECK (configuration = 'core' OR configuration ~ '^[0-9a-f]{64}$'),
    ADD COLUMN layers text[] CHECK (layers <@ ARRAY['core','workspace','member']);
