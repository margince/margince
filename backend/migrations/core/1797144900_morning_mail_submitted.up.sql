-- The morning mail is claimed before the relay is called, so mail_attempted_at
-- says an attempt began and not that a message left. mail_submitted_at is
-- stamped once the relay accepted the message. mail_decisions holds, per deal
-- the message named, a fingerprint of the advice it carried. The next edition
-- compares against it to mark advice that did not change.
SET LOCAL lock_timeout = '3s';

ALTER TABLE brief_run ADD COLUMN IF NOT EXISTS mail_submitted_at timestamptz;
ALTER TABLE brief_run ADD COLUMN IF NOT EXISTS mail_decisions jsonb;
