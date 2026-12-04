-- A webhook delivery that the saved secret of the account it names did not sign
-- is counted on that account. The count sits on the account's one state row, so
-- refusals add no rows however many arrive.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state
    ADD COLUMN refused_deliveries integer NOT NULL DEFAULT 0,
    ADD COLUMN refused_since timestamptz,
    ADD COLUMN last_refused_at timestamptz;
