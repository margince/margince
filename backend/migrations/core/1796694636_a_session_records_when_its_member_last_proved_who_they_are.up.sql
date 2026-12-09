SET LOCAL lock_timeout = '3s';

-- When the member behind a session last proved who they are: at sign-in, and
-- again at each re-prompt. An admin act asks for a recent proof. A session
-- older than this column proved itself when it began.
ALTER TABLE session ADD COLUMN proved_at timestamptz;
UPDATE session SET proved_at = created_at;
ALTER TABLE session ALTER COLUMN proved_at SET DEFAULT now(), ALTER COLUMN proved_at SET NOT NULL;
