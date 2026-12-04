-- A webhook delivery that no saved secret signs is refused, and the account it
-- names counts it. One row per account holds the count, so no caller can grow it.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_sync_state
    ADD COLUMN refused_deliveries integer NOT NULL DEFAULT 0,
    ADD COLUMN refused_since timestamptz,
    ADD COLUMN last_refused_at timestamptz;
