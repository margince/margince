-- The previous migration's down file rebuilds the partial evidence index on
-- this column.
SET LOCAL lock_timeout = '3s';

ALTER TABLE conversation_claim ADD COLUMN archived_at timestamptz;
