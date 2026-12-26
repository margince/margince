-- A colleague who answers a question about forwarded messages with no usable
-- contact card is told again for each such answer, up to a limit per set, so
-- two automatic accounts cannot answer each other without end. ask_hint_count
-- counts the reminders sent, and a set reminded once already starts at one.
-- ask_hinted_at stays while a worker of the release before may still run: it
-- writes that column until it is replaced. An answer before its question earns
-- the note 'early', and each reply that earns a reminder leaves a 'hint' receipt,
-- so a reply delivered twice spends one. The next migration validates the check.
SET LOCAL lock_timeout = '2s';

ALTER TABLE raw_capture ADD COLUMN ask_hint_count smallint NOT NULL DEFAULT 0;
UPDATE raw_capture SET ask_hint_count = 1 WHERE held_by IS NOT NULL AND ask_hinted_at IS NOT NULL;

ALTER TABLE capture_chat_notice DROP CONSTRAINT capture_chat_notice_kind_check;
ALTER TABLE capture_chat_notice ADD CONSTRAINT capture_chat_notice_kind_check
    CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide', 'pick', 'early', 'hint')) NOT VALID;
