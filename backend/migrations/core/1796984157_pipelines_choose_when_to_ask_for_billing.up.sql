SET LOCAL lock_timeout = '3s';
ALTER TABLE pipeline ADD COLUMN IF NOT EXISTS billing_asked_from_stage_id uuid REFERENCES stage(id) ON DELETE SET NULL;
