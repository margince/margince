-- Go decides when a mail is written whether its own words only close the
-- thread. NULL means undecided, so mail stored earlier keeps waiting for an answer.
SET LOCAL lock_timeout = '3s';

ALTER TABLE activity ADD COLUMN closes_thread boolean;

COMMENT ON COLUMN activity.closes_thread IS
    'True when the sender''s own words are only a closing: thanks, done, a sign-off. NULL is undecided, never false by default.';
