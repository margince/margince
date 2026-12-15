SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    DROP CONSTRAINT IF EXISTS channel_connection_signup_kind_check,
    DROP COLUMN IF EXISTS signup_kind;
