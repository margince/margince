-- Narrowing the kind back.
--
-- The marks are deleted. A mark is a member's own standing statement and has no
-- kind it could become without widening who it covers: as an `in_person` row it
-- would count for every colleague and expire with the reply window. Setting and
-- removing a mark each left an audit row that keeps the member and the reason.
SET LOCAL lock_timeout = '3s';

DELETE FROM consent_qualifying_event WHERE kind = 'known_personally';

ALTER TABLE consent_qualifying_event
  DROP CONSTRAINT IF EXISTS consent_qualifying_event_evidence;

ALTER TABLE consent_qualifying_event
  ADD CONSTRAINT consent_qualifying_event_evidence
  CHECK (
    (kind IN ('in_person'::text, 'requested_by_subject'::text)
        AND note IS NOT NULL)
    OR (kind NOT IN ('in_person'::text, 'requested_by_subject'::text)
        AND source_entity_type IS NOT NULL
        AND source_entity_id IS NOT NULL)) NOT VALID;

ALTER TABLE consent_qualifying_event
  DROP CONSTRAINT IF EXISTS consent_qualifying_event_kind_check;

ALTER TABLE consent_qualifying_event
  ADD CONSTRAINT consent_qualifying_event_kind_check
  CHECK (kind = ANY (ARRAY['inbound_message'::text, 'inquiry'::text,
                           'active_deal'::text, 'in_person'::text,
                           'meeting'::text, 'requested_by_subject'::text])) NOT VALID;

-- Validated here, not left NOT VALID: a full rollback must end on the schema the
-- constraints had before, and the marks that would fail them are gone above.
ALTER TABLE consent_qualifying_event VALIDATE CONSTRAINT consent_qualifying_event_evidence;
ALTER TABLE consent_qualifying_event VALIDATE CONSTRAINT consent_qualifying_event_kind_check;
