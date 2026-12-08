-- A business message that arrives while its account waits for approval again is
-- not kept. It is counted on the account's one state row, so the admin sees what
-- the wait cost, and approval sets the count back to zero.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state
    ADD COLUMN held_for_approval integer NOT NULL DEFAULT 0;
