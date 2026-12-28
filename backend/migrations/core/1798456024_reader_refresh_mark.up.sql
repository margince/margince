SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_thread_verdict ADD COLUMN reader_refreshed_at timestamptz;
