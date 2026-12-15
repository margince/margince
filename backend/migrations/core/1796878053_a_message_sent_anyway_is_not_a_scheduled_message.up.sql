-- A held refusal is stored as a scheduled_send row so "Send anyway" can resume
-- it, but nobody picked a send time for it. born_held says so, and stays true
-- until someone does pick a time.
SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send ADD COLUMN IF NOT EXISTS born_held boolean NOT NULL DEFAULT false;

-- The held insert wrote the placeholder zone and the moment of the refusal as
-- the send time, so its send time is its creation. A timed send was set for a
-- later moment, even one a refusal later held.
UPDATE scheduled_send s
   SET born_held = true
 WHERE s.born_held = false
   AND s.scheduled_wall IS NULL
   AND s.scheduled_tz = 'UTC'
   AND s.scheduled_at BETWEEN s.created_at - interval '1 minute' AND s.created_at + interval '1 minute'
   AND EXISTS (SELECT 1 FROM communication_review r WHERE r.delivery_intent_id = s.id);
