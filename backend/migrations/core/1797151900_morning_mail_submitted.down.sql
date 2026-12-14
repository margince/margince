SET LOCAL lock_timeout = '3s';

ALTER TABLE brief_run DROP COLUMN IF EXISTS mail_decisions;
ALTER TABLE brief_run DROP COLUMN IF EXISTS mail_submitted_at;
