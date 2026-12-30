SET LOCAL lock_timeout = '3s';

ALTER TABLE home_layout
    ADD COLUMN preference_revision uuid,
    ADD COLUMN preferences jsonb NOT NULL DEFAULT '{}',
    ADD CONSTRAINT home_preferences_bounded CHECK (
        jsonb_typeof(preferences) = 'object'
        AND octet_length(preferences::text) <= 32768
    ) NOT VALID;
