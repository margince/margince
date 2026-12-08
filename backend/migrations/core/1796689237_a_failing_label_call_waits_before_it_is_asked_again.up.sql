-- A message whose labelling call failed for a reason that is neither a decline
-- nor a deferral waits until this time, so it no longer heads the backlog on
-- every tick. A change to its text clears it, as it clears the decline stamps.
SET LOCAL lock_timeout = '3s';

ALTER TABLE activity ADD COLUMN capture_label_retry_at timestamptz;
