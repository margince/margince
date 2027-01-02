-- A colleague who names a customer whose account no contact holds, while
-- contacts they may see share the customer's name, is asked which contact it is
-- before anything is filed. The held forwards keep the customer's account and
-- name and the contacts offered, in the order they were numbered, until the
-- reply. ask_choice_at orders the questions, and ask_choice_retold_at marks the
-- one repeat of the choices. The notices
-- 'choose' and 'rechoose' ask, and 'kept' answers a filing on a contact the
-- colleague may not change. A choice question the network refused is sent again:
-- send_attempts counts the tries and send_next_at holds the next one. The next
-- migration validates the check.
SET LOCAL lock_timeout = '2s';

ALTER TABLE raw_capture ADD COLUMN ask_choice_user text;
ALTER TABLE raw_capture ADD COLUMN ask_choice_name text;
ALTER TABLE raw_capture ADD COLUMN ask_choice_contacts uuid[];
ALTER TABLE raw_capture ADD COLUMN ask_choice_retold_at timestamptz;
ALTER TABLE raw_capture ADD COLUMN ask_choice_at timestamptz;

ALTER TABLE capture_chat_notice ADD COLUMN send_attempts smallint NOT NULL DEFAULT 0;
ALTER TABLE capture_chat_notice ADD COLUMN send_next_at timestamptz;

ALTER TABLE capture_chat_notice DROP CONSTRAINT capture_chat_notice_kind_check;
ALTER TABLE capture_chat_notice ADD CONSTRAINT capture_chat_notice_kind_check
    CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide', 'pick', 'early', 'hint', 'choose', 'rechoose', 'kept')) NOT VALID;
