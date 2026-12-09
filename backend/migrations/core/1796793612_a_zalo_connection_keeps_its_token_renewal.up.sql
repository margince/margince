-- When a Zalo Official Account's access token expires, when its pair was last
-- renewed, and why the last renewal failed. The pair itself stays sealed behind
-- credential_ref; these columns hold no part of it, so the account list reads
-- them without unsealing anything. Every writer of a renewed pair sets the two
-- times and clears the refusal in the transaction that names the pair. A row
-- from before these columns holds NULL until its next renewal.
-- The check is NOT VALID here and validated in the next file, so its scan runs
-- under the lighter lock (1787968163_the_brief_currency_check_is_validated).
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    ADD COLUMN token_expires_at timestamptz,
    ADD COLUMN token_renewed_at timestamptz,
    ADD COLUMN token_renewal_refusal text,
    ADD CONSTRAINT channel_connection_token_renewal_refusal_check
        CHECK (token_renewal_refusal IN ('grant_refused', 'renewal_lost', 'unreachable', 'rate_limited', 'renewal_failed')) NOT VALID;
