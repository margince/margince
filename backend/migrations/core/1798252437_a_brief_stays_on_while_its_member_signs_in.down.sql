-- Reverses 1798252437. The longer end dates stay: each is still a passport's own.
SET LOCAL lock_timeout = '3s';
ALTER TABLE agent_standing_grant DROP COLUMN stop_told_at;
ALTER TABLE passport DROP COLUMN revoked_with_credentials;
