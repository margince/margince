SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_backfill DROP CONSTRAINT IF EXISTS capture_backfill_window_span_or_file;
DELETE FROM capture_backfill WHERE source IS NOT NULL;
ALTER TABLE capture_backfill
  ADD CONSTRAINT capture_backfill_window_or_span CHECK (
    (window_months IS NOT NULL AND recovers_from IS NULL AND recovers_to IS NULL)
    OR (window_months IS NULL AND recovers_from IS NOT NULL AND recovers_to IS NOT NULL
        AND recovers_from < recovers_to)
  ) NOT VALID;
ALTER TABLE capture_backfill DROP COLUMN IF EXISTS source;
