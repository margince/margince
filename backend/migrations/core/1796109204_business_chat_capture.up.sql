SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    ADD COLUMN capture_enabled boolean NOT NULL DEFAULT true,
    ADD COLUMN capture_resumed_at timestamptz;

ALTER TABLE raw_capture ADD COLUMN chat_capture_epoch timestamptz;
