-- Put the check back as this migration found it: present and not validated.
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    DROP CONSTRAINT channel_connection_token_renewal_refusal_check,
    ADD CONSTRAINT channel_connection_token_renewal_refusal_check
        CHECK (token_renewal_refusal IN ('grant_refused', 'renewal_lost', 'unreachable', 'rate_limited', 'renewal_failed')) NOT VALID;
