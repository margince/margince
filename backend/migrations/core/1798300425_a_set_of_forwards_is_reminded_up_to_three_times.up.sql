-- A colleague who answers a question about forwarded messages with no usable
-- contact card is told again for each such answer, up to a limit per set, so
-- two automatic accounts cannot answer each other without end. ask_hint_count
-- counts the reminders sent and replaces ask_hinted_at, which allowed one. An
-- answer sent before its question earns its own note, the kind 'early'. The
-- next migration validates the kind check.
SET LOCAL lock_timeout = '2s';

ALTER TABLE raw_capture ADD COLUMN ask_hint_count smallint NOT NULL DEFAULT 0;
ALTER TABLE raw_capture DROP COLUMN ask_hinted_at;

ALTER TABLE capture_chat_notice DROP CONSTRAINT capture_chat_notice_kind_check;
ALTER TABLE capture_chat_notice ADD CONSTRAINT capture_chat_notice_kind_check
    CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide', 'pick', 'early')) NOT VALID;
