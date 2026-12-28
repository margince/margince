SET LOCAL lock_timeout = '3s';
ALTER TABLE conversation_claim ADD COLUMN invitees text[];
