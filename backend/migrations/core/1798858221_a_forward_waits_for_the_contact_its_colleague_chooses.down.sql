-- Reverses 1798858221. A forward waiting for its contact is asked about again by the
-- release before, which files it on the contact its ensure finds.
SET LOCAL lock_timeout = '2s';
UPDATE raw_capture SET ask_sent_at = NULL, ask_claimed_at = NULL, ask_attempts = 0, ask_next_at = NULL
 WHERE held_by IS NOT NULL AND ask_choice_user IS NOT NULL;
DELETE FROM capture_chat_notice WHERE kind IN ('choose', 'rechoose', 'kept');
ALTER TABLE capture_chat_notice DROP CONSTRAINT capture_chat_notice_kind_check;
ALTER TABLE capture_chat_notice ADD CONSTRAINT capture_chat_notice_kind_check
    CHECK (kind IN ('confirmed', 'filed', 'settled', 'guide', 'pick', 'early', 'hint')) NOT VALID;
ALTER TABLE capture_chat_notice DROP COLUMN send_next_at;
ALTER TABLE capture_chat_notice DROP COLUMN send_attempts;
ALTER TABLE raw_capture DROP COLUMN ask_choice_at;
ALTER TABLE raw_capture DROP COLUMN ask_choice_retold_at;
ALTER TABLE raw_capture DROP COLUMN ask_choice_contacts;
ALTER TABLE raw_capture DROP COLUMN ask_choice_name;
ALTER TABLE raw_capture DROP COLUMN ask_choice_user;
