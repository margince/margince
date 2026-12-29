SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send
  ADD COLUMN sent_by_hand_at timestamptz,
  ADD COLUMN sent_by_hand_reviewed_at timestamptz;
