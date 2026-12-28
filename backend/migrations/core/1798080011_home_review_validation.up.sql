SET LOCAL lock_timeout = '3s';

-- A single reply can fail several checks. Keep only local fact numbers and
-- measurements, with the same lifetime as the call.
CREATE TABLE home_review_validation (
    ai_call_id uuid NOT NULL REFERENCES ai_call(id) ON DELETE CASCADE,
    ordinal integer NOT NULL,
    turn integer NOT NULL,
    rule varchar(48) NOT NULL,
    fact_kind varchar(24) NOT NULL,
    fact_number integer NOT NULL,
    happened_chars integer NOT NULL,
    reason_chars integer NOT NULL,
    next_chars integer NOT NULL,
    outcome varchar(16) NOT NULL CHECK (outcome IN ('repaired','requested','corrected','gave_up')),
    PRIMARY KEY (ai_call_id, ordinal)
);
DO $$
BEGIN
    IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'margince_app') THEN
        GRANT SELECT, INSERT, DELETE ON home_review_validation TO margince_app;
        REVOKE UPDATE ON home_review_validation FROM margince_app;
    END IF;
END $$;
