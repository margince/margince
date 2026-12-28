SET LOCAL lock_timeout = '3s';
ALTER TABLE deal_room_participant ADD COLUMN update_claims uuid[] NOT NULL DEFAULT '{}';
