SET LOCAL lock_timeout = '3s';
ALTER TABLE deal_room_participant DROP COLUMN updates_stopped_at, DROP COLUMN updates_sent_at, DROP COLUMN stop_token;
