SET LOCAL lock_timeout = '3s';

ALTER TABLE consent_qualifying_event
  DROP CONSTRAINT IF EXISTS consent_qualifying_event_kind_check,
  ADD CONSTRAINT consent_qualifying_event_kind_check
  CHECK (kind = ANY (ARRAY['inbound_message'::text, 'inquiry'::text,
                           'active_deal'::text, 'in_person'::text,
                           'meeting'::text, 'requested_by_subject'::text,
                           'known_personally'::text])) NOT VALID;

ALTER TABLE consent_qualifying_event
  DROP CONSTRAINT IF EXISTS consent_qualifying_event_evidence,
  ADD CONSTRAINT consent_qualifying_event_evidence
  CHECK (
    (kind IN ('in_person'::text, 'requested_by_subject'::text, 'known_personally'::text)
        AND note IS NOT NULL)
    OR (kind NOT IN ('in_person'::text, 'requested_by_subject'::text, 'known_personally'::text)
        AND source_entity_type IS NOT NULL
        AND source_entity_id IS NOT NULL)) NOT VALID;
