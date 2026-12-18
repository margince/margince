-- Reverses 1797583615.
SET LOCAL lock_timeout = '2s';
DROP TABLE activity_mail_assessment;
ALTER TABLE capture_import DROP COLUMN mail_due_at;
