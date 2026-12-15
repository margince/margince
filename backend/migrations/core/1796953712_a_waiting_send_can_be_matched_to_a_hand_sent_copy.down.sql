SET LOCAL lock_timeout = '3s';
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM comms_outbound WHERE sent_by_hand_activity_id IS NOT NULL AND parked_at IS NULL AND status = 'parked') THEN
  RAISE EXCEPTION 'Hand-sent delivery decisions must be preserved; restore a backup to return to an older schema';
 END IF;
END $$;
ALTER TABLE comms_outbound DROP COLUMN IF EXISTS sent_by_hand_activity_id;
