SET LOCAL lock_timeout = '3s';
ALTER TABLE channel_connection ADD COLUMN business_can_reply boolean;
