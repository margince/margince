-- Reverses 1798130000.
SET LOCAL lock_timeout = '2s';
ALTER TABLE activity_mail_assessment DROP COLUMN configuration, DROP COLUMN layers;
