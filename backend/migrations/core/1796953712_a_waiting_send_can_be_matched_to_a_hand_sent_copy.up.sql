SET LOCAL lock_timeout = '3s';
ALTER TABLE comms_outbound ADD COLUMN IF NOT EXISTS sent_by_hand_activity_id uuid REFERENCES activity(id) ON DELETE SET NULL;
