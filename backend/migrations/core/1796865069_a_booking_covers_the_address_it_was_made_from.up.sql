-- A public booking is its booker's request for the address they booked from.
-- A booking stored before it recorded that address gets it from its
-- invitation's first attendee, which is the booker.
SET LOCAL lock_timeout = '3s';

UPDATE consent_qualifying_event q
   SET recorded_for_addresses = ARRAY[lower(btrim(mi.appointment->'Attendees'->>0))]
  FROM meeting_invitation mi
 WHERE mi.activity_id = q.source_entity_id
   AND q.kind = 'inquiry' AND q.source = 'captured' AND q.source_entity_type = 'activity'
   AND q.recorded_for_addresses IS NULL
   AND btrim(coalesce(mi.appointment->'Attendees'->>0, '')) <> '';
