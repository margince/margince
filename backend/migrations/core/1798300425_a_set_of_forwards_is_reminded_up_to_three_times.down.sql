-- Reverses 1798300425. A set reminded since keeps its mark, so the release
-- before does not remind it once more.
SET LOCAL lock_timeout = '2s';
DELETE FROM capture_chat_notice WHERE kind IN ('early', 'hint');
ALTER TABLE capture_chat_notice DROP CONSTRAINT capture_chat_notice_kind_check;
ALTER TABLE capture_chat_notice ADD CONSTRAINT capture_chat_notice_kind_check
    CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide', 'pick')) NOT VALID;
UPDATE raw_capture SET ask_hinted_at = now() WHERE held_by IS NOT NULL AND ask_hint_count > 0 AND ask_hinted_at IS NULL;
ALTER TABLE raw_capture DROP COLUMN ask_hint_count;
