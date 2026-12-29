SET LOCAL lock_timeout = '3s';

CREATE TABLE home_advice_revision (
    id uuid PRIMARY KEY,
    reader_id uuid NOT NULL REFERENCES app_user(id) ON DELETE CASCADE,
    passport_id uuid NOT NULL REFERENCES passport(id) ON DELETE CASCADE,
    widget text NOT NULL,
    subject_type text NOT NULL,
    subject_id uuid NOT NULL,
    purpose text NOT NULL,
    source_id uuid NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    generation bigint NOT NULL CHECK (generation > 0),
    schema_version integer NOT NULL CHECK (schema_version > 0),
    facts_key text NOT NULL,
    ruleset text NOT NULL,
    evidence jsonb NOT NULL CHECK (jsonb_typeof(evidence) = 'array'),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    judged_at timestamptz NOT NULL,
    published_at timestamptz NOT NULL,
    good_until timestamptz NOT NULL,
    max_age_seconds integer NOT NULL CHECK (max_age_seconds > 0),
    withdrawn_at timestamptz,
    CHECK (judged_at <= published_at AND judged_at < good_until),
    CHECK (octet_length(payload::text) + octet_length(evidence::text) <= 16384),
    UNIQUE (reader_id, widget, subject_type, subject_id, purpose, source_id, revision)
);

CREATE INDEX home_advice_passport ON home_advice_revision (passport_id);
CREATE INDEX home_advice_evidence ON home_advice_revision USING gin (evidence jsonb_path_ops);
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE home_advice_revision TO margince_app;
