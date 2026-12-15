SET LOCAL lock_timeout = '3s';
ALTER TABLE pipeline DROP COLUMN IF EXISTS billing_asked_from_stage_id;
