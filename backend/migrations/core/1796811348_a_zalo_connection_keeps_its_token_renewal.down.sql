SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    DROP CONSTRAINT IF EXISTS channel_connection_token_renewal_refusal_check,
    DROP COLUMN IF EXISTS token_renewal_refusal,
    DROP COLUMN IF EXISTS token_renewed_at,
    DROP COLUMN IF EXISTS token_expires_at;
