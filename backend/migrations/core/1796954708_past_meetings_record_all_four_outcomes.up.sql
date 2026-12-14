SET LOCAL lock_timeout = '3s';
ALTER TABLE activity DROP CONSTRAINT activity_meeting_status_check;
ALTER TABLE activity ADD CONSTRAINT activity_meeting_status_check CHECK (meeting_status IS NULL OR meeting_status IN ('booked','held','no_show','canceled','rescheduled')) NOT VALID;
ALTER TABLE activity_meeting_history DROP CONSTRAINT activity_meeting_history_status_check;
ALTER TABLE activity_meeting_history ADD CONSTRAINT activity_meeting_history_status_check CHECK (status IN ('booked','held','no_show','canceled','rescheduled')) NOT VALID;
ALTER TABLE activity ADD COLUMN IF NOT EXISTS meeting_canceled_by text;
ALTER TABLE activity ADD CONSTRAINT activity_meeting_canceled_by_check CHECK (meeting_canceled_by IS NULL OR meeting_canceled_by IN ('them','us','other')) NOT VALID;
ALTER TABLE activity ADD CONSTRAINT activity_meeting_canceled_by_status_check CHECK (meeting_canceled_by IS NULL OR meeting_status IS NOT DISTINCT FROM 'canceled') NOT VALID;
ALTER TABLE meeting_invitation DROP CONSTRAINT meeting_invitation_command_check;
ALTER TABLE meeting_invitation ADD CONSTRAINT meeting_invitation_command_check CHECK (command IN ('create','update','cancel','none')) NOT VALID;
CREATE OR REPLACE FUNCTION audit_redacted_image(kind text, payload jsonb) RETURNS jsonb
LANGUAGE plpgsql IMMUTABLE AS $$DECLARE
  kept jsonb := '{}'::jsonb;
  field text;
  held jsonb;
  value text;
BEGIN
  IF jsonb_typeof(payload) IS DISTINCT FROM 'object' THEN
    RETURN NULL;
  END IF;
  FOR field, held IN SELECT key, item FROM jsonb_each(payload) entry(key, item) LOOP
    value := held #>> '{}';
    IF field = 'status' AND jsonb_typeof(held) = 'string'
       AND ((kind = 'lead' AND value IN ('new','contacted','engaged','promoted','disqualified'))
         OR (kind = 'data_subject_request' AND value IN ('open','in_progress','fulfilled','rejected'))) THEN
      kept := kept || jsonb_build_object(field, held);
    ELSIF kind = 'data_subject_request' AND field IN ('resolution','dispute_open')
          AND jsonb_typeof(held) = 'boolean' THEN
      kept := kept || jsonb_build_object(field, held);
    ELSIF kind = 'activity' THEN
      IF (field = 'meeting_status' AND value IN ('booked','held','no_show','canceled','rescheduled'))
         OR (field = 'occurred_precision' AND value IN ('instant','day'))
         OR (field = 'occurred_at' AND jsonb_typeof(held) = 'string'
             AND value ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[+-][0-9]{2}:[0-9]{2})$') THEN
        kept := kept || jsonb_build_object(field, held);
      ELSIF field = 'commitment_admission_redacted' AND held <> 'null'::jsonb THEN
        kept := kept || jsonb_build_object(field, true);
      END IF;
    END IF;
  END LOOP;
  RETURN nullif(kept, '{}'::jsonb);
END;
$$;
