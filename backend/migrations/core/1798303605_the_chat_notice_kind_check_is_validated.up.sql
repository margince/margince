-- Every note was written under the kind check, so validating it finds no row to
-- refuse. It runs in a migration of its own so the scan holds no ACCESS EXCLUSIVE.
SET LOCAL lock_timeout = '3s';

ALTER TABLE capture_chat_notice VALIDATE CONSTRAINT capture_chat_notice_kind_check;
