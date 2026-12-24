-- Reverses 1798129181.
SET LOCAL lock_timeout = '2s';
ALTER TABLE raw_capture DROP COLUMN ask_acked_at;
DROP TABLE capture_chat_notice;
