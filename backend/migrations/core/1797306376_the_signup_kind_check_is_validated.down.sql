-- Put the check back as this migration found it: present and not validated.
SET LOCAL lock_timeout = '3s';

ALTER TABLE channel_connection
    DROP CONSTRAINT channel_connection_signup_kind_check,
    ADD CONSTRAINT channel_connection_signup_kind_check
        CHECK (signup_kind IN ('coexistence', 'cloud_api')) NOT VALID;
