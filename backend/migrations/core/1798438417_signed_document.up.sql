SET LOCAL lock_timeout = '3s';
ALTER TABLE attachment ADD COLUMN signed_on date;
