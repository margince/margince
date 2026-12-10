-- A history import may read folders its mailbox owner picked besides the
-- standing ones. The run keeps each pick's provider id with its path, so the
-- preview and every page read one scope.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_backfill
    ADD COLUMN IF NOT EXISTS folders jsonb;
