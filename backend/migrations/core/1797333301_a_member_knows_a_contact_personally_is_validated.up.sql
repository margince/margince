SET LOCAL lock_timeout = '3s';

ALTER TABLE consent_qualifying_event
  VALIDATE CONSTRAINT consent_qualifying_event_kind_check;

ALTER TABLE consent_qualifying_event
  VALIDATE CONSTRAINT consent_qualifying_event_evidence;
