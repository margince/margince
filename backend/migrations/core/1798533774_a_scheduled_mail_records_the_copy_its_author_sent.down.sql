SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send
  DROP COLUMN sent_by_hand_reviewed_at,
  DROP COLUMN sent_by_hand_at;
