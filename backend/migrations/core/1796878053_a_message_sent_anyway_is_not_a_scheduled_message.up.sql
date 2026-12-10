-- A held refusal is stored as a scheduled_send row so "Send anyway" can resume
-- it, but nobody picked a send time for it. born_held says so, and stays true
-- until someone does pick a time.
SET LOCAL lock_timeout = '3s';

ALTER TABLE scheduled_send ADD COLUMN IF NOT EXISTS born_held boolean NOT NULL DEFAULT false;

-- A row a refusal review points at, with no local time and the placeholder
-- zone the held insert wrote, was born held.
UPDATE scheduled_send s
   SET born_held = true
 WHERE s.born_held = false
   AND s.scheduled_wall IS NULL
   AND s.scheduled_tz = 'UTC'
   AND EXISTS (SELECT 1 FROM communication_review r WHERE r.delivery_intent_id = s.id);
