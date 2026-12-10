SET LOCAL lock_timeout = '3s';

-- A file import reads a stored file instead of a provider window, so it has
-- no window and no span; its source names the file and the folders chosen.
ALTER TABLE capture_backfill ADD COLUMN source jsonb;

ALTER TABLE capture_backfill DROP CONSTRAINT IF EXISTS capture_backfill_window_or_span;
ALTER TABLE capture_backfill
  ADD CONSTRAINT capture_backfill_window_span_or_file CHECK (
    (window_months IS NOT NULL AND recovers_from IS NULL AND recovers_to IS NULL AND source IS NULL)
    OR (window_months IS NULL AND recovers_from IS NOT NULL AND recovers_to IS NOT NULL
        AND recovers_from < recovers_to AND source IS NULL)
    OR (window_months IS NULL AND recovers_from IS NULL AND recovers_to IS NULL
        AND source IS NOT NULL AND jsonb_typeof(source) = 'object')
  ) NOT VALID;
