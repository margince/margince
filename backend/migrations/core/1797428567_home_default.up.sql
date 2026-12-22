SET LOCAL lock_timeout = '3s';
-- Existing answers are personal. Only the server can mark a Home default.
ALTER TABLE agent_standing_grant ADD COLUMN defaulted boolean NOT NULL DEFAULT false;
