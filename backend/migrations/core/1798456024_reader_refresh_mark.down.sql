SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_thread_verdict DROP COLUMN reader_refreshed_at;
