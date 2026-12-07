SET LOCAL lock_timeout = '3s';

-- Its own file, because VALIDATE scans the table and the ADD before it must
-- not hold a lock for that scan.
ALTER TABLE capture_backfill VALIDATE CONSTRAINT capture_backfill_window_or_span;
