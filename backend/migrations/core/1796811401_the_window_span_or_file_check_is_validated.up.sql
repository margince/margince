SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_backfill VALIDATE CONSTRAINT capture_backfill_window_span_or_file;
