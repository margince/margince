-- Which kind of number an Embedded Signup connected: one that stays in the
-- WhatsApp Business app (coexistence) or one on the Cloud API alone. The
-- account list reads it without unsealing anything, and Connect with Meta
-- again starts on the same kind. Every writer of a WhatsApp token sets it in
-- the transaction that names the token; a number entered by hand holds NULL,
-- and so does a row from before this column until its next signup.
-- The check is NOT VALID here and validated in the next file, so its scan runs
-- under the lighter lock (1787968163_the_brief_currency_check_is_validated).
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    ADD COLUMN signup_kind text,
    ADD CONSTRAINT channel_connection_signup_kind_check
        CHECK (signup_kind IN ('coexistence', 'cloud_api')) NOT VALID;
