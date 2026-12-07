SET LOCAL lock_timeout = '3s';

-- A recovery reads back the period a sync left unread. It has no window of
-- the owner's choosing, so it holds none, and its span is what it reads.
ALTER TABLE capture_backfill
  ALTER COLUMN window_months DROP NOT NULL,
  ADD COLUMN recovers_from timestamptz,
  ADD COLUMN recovers_to timestamptz;

-- A run is a window or a span, never both and never neither.
ALTER TABLE capture_backfill
  ADD CONSTRAINT capture_backfill_window_or_span CHECK (
    (window_months IS NOT NULL AND recovers_from IS NULL AND recovers_to IS NULL)
    OR (window_months IS NULL AND recovers_from IS NOT NULL AND recovers_to IS NOT NULL
        AND recovers_from < recovers_to)
  ) NOT VALID;
