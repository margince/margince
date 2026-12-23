-- Hidden mail waits like archived and restricted mail, and a restore wakes it.
-- The queue parks mail that was hidden earlier when it next comes due.
SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION public.reschedule_pending_mail() RETURNS trigger
LANGUAGE plpgsql AS $$DECLARE
    suspended boolean := NEW.archived_at IS NOT NULL OR NEW.restricted_at IS NOT NULL OR NEW.hidden_at IS NOT NULL;
BEGIN
    UPDATE public.capture_import
    SET mail_waiting = suspended, mail_due_at = CASE WHEN NOT suspended THEN now() END
    WHERE activity_id = NEW.id AND (mail_waiting OR mail_due_at IS NOT NULL);
    RETURN NULL;
END;
$$;

DROP TRIGGER reschedule_pending_mail ON public.activity;
CREATE TRIGGER reschedule_pending_mail
AFTER UPDATE OF archived_at, restricted_at, hidden_at, subject, body, body_completeness, original_mail_context ON public.activity
FOR EACH ROW WHEN (NEW.kind = 'email' AND
    (OLD.archived_at IS DISTINCT FROM NEW.archived_at OR OLD.restricted_at IS DISTINCT FROM NEW.restricted_at OR OLD.hidden_at IS DISTINCT FROM NEW.hidden_at
     OR OLD.subject IS DISTINCT FROM NEW.subject OR OLD.body_completeness IS DISTINCT FROM NEW.body_completeness
     OR OLD.original_mail_context IS DISTINCT FROM NEW.original_mail_context OR OLD.body IS DISTINCT FROM NEW.body))
EXECUTE FUNCTION public.reschedule_pending_mail();
