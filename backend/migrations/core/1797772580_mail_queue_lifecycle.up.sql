SET LOCAL lock_timeout = '3s';

ALTER TABLE public.capture_import
    ADD COLUMN mail_waiting boolean NOT NULL DEFAULT false,
    ADD COLUMN mail_review_lease timestamptz;

-- Only imports already in the queue may wake. Editing a historical message
-- or restoring a completed one must not opt its readers into assessment.
CREATE FUNCTION public.reschedule_pending_mail() RETURNS trigger
LANGUAGE plpgsql AS $$DECLARE
    suspended boolean := NEW.archived_at IS NOT NULL OR NEW.restricted_at IS NOT NULL;
BEGIN
    UPDATE public.capture_import
    SET mail_waiting = suspended, mail_due_at = CASE WHEN NOT suspended THEN now() END
    WHERE activity_id = NEW.id AND (mail_waiting OR mail_due_at IS NOT NULL);
    RETURN NULL;
END;
$$;

CREATE TRIGGER reschedule_pending_mail
AFTER UPDATE OF archived_at, restricted_at, subject, body, body_completeness, original_mail_context ON public.activity
FOR EACH ROW WHEN (NEW.kind = 'email' AND
    (OLD.archived_at IS DISTINCT FROM NEW.archived_at OR OLD.restricted_at IS DISTINCT FROM NEW.restricted_at
     OR OLD.subject IS DISTINCT FROM NEW.subject OR OLD.body_completeness IS DISTINCT FROM NEW.body_completeness
     OR OLD.original_mail_context IS DISTINCT FROM NEW.original_mail_context OR OLD.body IS DISTINCT FROM NEW.body))
EXECUTE FUNCTION public.reschedule_pending_mail();
