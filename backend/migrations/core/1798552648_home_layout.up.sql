SET LOCAL lock_timeout = '3s';

CREATE TABLE home_layout (
    user_id uuid PRIMARY KEY REFERENCES app_user(id) ON DELETE CASCADE,
    revision bigint NOT NULL CHECK (revision > 0),
    schema_version integer NOT NULL CHECK (schema_version > 0),
    preset text NOT NULL CHECK (octet_length(preset) BETWEEN 1 AND 64),
    preset_version integer NOT NULL CHECK (preset_version > 0),
    panels jsonb CHECK (jsonb_typeof(panels) = 'array'
        AND jsonb_array_length(panels) <= 64 AND octet_length(panels::text) <= 32768)
);
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE home_layout TO margince_app;
