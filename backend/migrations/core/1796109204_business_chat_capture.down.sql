SET LOCAL lock_timeout = '3s';

ALTER TABLE raw_capture DROP COLUMN chat_capture_epoch;

ALTER TABLE channel_connection
    DROP COLUMN capture_resumed_at,
    DROP COLUMN capture_enabled;
