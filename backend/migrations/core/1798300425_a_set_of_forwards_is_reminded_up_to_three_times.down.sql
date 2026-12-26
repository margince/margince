-- Reverses 1798300425.
SET LOCAL lock_timeout = '2s';
DELETE FROM capture_chat_notice WHERE kind = 'early';
ALTER TABLE capture_chat_notice DROP CONSTRAINT capture_chat_notice_kind_check;
ALTER TABLE capture_chat_notice ADD CONSTRAINT capture_chat_notice_kind_check
    CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide', 'pick')) NOT VALID;
ALTER TABLE raw_capture ADD COLUMN ask_hinted_at timestamptz;
ALTER TABLE raw_capture DROP COLUMN ask_hint_count;
