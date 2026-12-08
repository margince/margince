-- A business message that arrives while its account waits for approval again is
-- not kept. It is counted on the account's one state row, so the admin sees what
-- the wait cost. Only the start or end of a wait writes 0, so a row any other
-- writer adds, or one from before the count, holds NULL: its wait began uncounted.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state ADD COLUMN held_for_approval integer;
