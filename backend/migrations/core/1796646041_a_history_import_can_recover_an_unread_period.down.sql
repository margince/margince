SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_backfill DROP CONSTRAINT IF EXISTS capture_backfill_window_or_span;
DELETE FROM capture_backfill WHERE window_months IS NULL;
ALTER TABLE capture_backfill
  ALTER COLUMN window_months SET NOT NULL,
  DROP COLUMN IF EXISTS recovers_to,
  DROP COLUMN IF EXISTS recovers_from;
