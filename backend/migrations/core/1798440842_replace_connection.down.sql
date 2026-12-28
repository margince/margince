SET LOCAL lock_timeout = '2s';
ALTER TABLE oauth_authorization_code DROP COLUMN replace_grant_id;
