SET LOCAL lock_timeout = '3s';

CREATE TABLE IF NOT EXISTS home_review (
    user_id uuid PRIMARY KEY REFERENCES app_user(id) ON DELETE CASCADE,
    revision uuid NOT NULL,
    passport_id uuid NOT NULL REFERENCES passport(id) ON DELETE CASCADE,
    cursor_hash bytea NOT NULL,
    reviewed_at timestamptz NOT NULL,
    next_at timestamptz NOT NULL,
    result jsonb NOT NULL
);
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE home_review TO margince_app;
