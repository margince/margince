-- A member can mark a contact as known personally: a standing basis for that
-- member's own one-to-one business mail, with the member's reason as the
-- evidence.
--
-- The mark is one more kind on consent_qualifying_event, written by the member
-- (captured_by names them) and ended by the existing retracted_at column. Like
-- the other hand-recorded kinds it has a note and no source row.
--
-- Both CHECKs are dropped and re-added because a CHECK cannot be altered in
-- place. Every value either constraint admitted before is still admitted, so
-- they are added NOT VALID and validated by the next migration, in its own
-- transaction.
SET LOCAL lock_timeout = '3s';

ALTER TABLE consent_qualifying_event
  DROP CONSTRAINT IF EXISTS consent_qualifying_event_kind_check;

ALTER TABLE consent_qualifying_event
  ADD CONSTRAINT consent_qualifying_event_kind_check
  CHECK (kind = ANY (ARRAY['inbound_message'::text, 'inquiry'::text,
                           'active_deal'::text, 'in_person'::text,
                           'meeting'::text, 'requested_by_subject'::text,
                           'known_personally'::text])) NOT VALID;

ALTER TABLE consent_qualifying_event
  DROP CONSTRAINT IF EXISTS consent_qualifying_event_evidence;

ALTER TABLE consent_qualifying_event
  ADD CONSTRAINT consent_qualifying_event_evidence
  CHECK (
    (kind IN ('in_person'::text, 'requested_by_subject'::text, 'known_personally'::text)
        AND note IS NOT NULL)
    OR (kind NOT IN ('in_person'::text, 'requested_by_subject'::text, 'known_personally'::text)
        AND source_entity_type IS NOT NULL
        AND source_entity_id IS NOT NULL)) NOT VALID;
