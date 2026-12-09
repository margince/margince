-- Validate the check the migration before this one added NOT VALID, in a
-- transaction of its own so the scan holds only SHARE UPDATE EXCLUSIVE. It
-- cannot fail: the column is new, so every row it scans holds NULL.
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection VALIDATE CONSTRAINT channel_connection_token_renewal_refusal_check;
