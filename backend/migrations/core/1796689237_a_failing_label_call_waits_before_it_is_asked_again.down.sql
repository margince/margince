-- A binary without the column asks a failing message again on every tick.
SET LOCAL lock_timeout = '3s';

ALTER TABLE activity DROP COLUMN capture_label_retry_at;
