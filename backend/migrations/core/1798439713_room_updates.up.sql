SET LOCAL lock_timeout = '3s';
ALTER TABLE deal_room_participant ADD COLUMN updates_stopped_at timestamptz, ADD COLUMN updates_sent_at timestamptz, ADD COLUMN stop_token uuid;
