SET LOCAL lock_timeout = '3s';
DROP TRIGGER reschedule_pending_mail ON public.activity;
DROP FUNCTION public.reschedule_pending_mail();

-- Keep the count and the restore in the same writer-free window.
LOCK TABLE public.capture_import IN ACCESS EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT FROM public.capture_import WHERE mail_waiting OFFSET 128) THEN
        RAISE EXCEPTION 'Too many waiting imports to downgrade. Pause capture and requeue waiting imports in batches first.';
    END IF;
END;
$$;
UPDATE public.capture_import SET mail_due_at = now() WHERE mail_waiting;
ALTER TABLE public.capture_import DROP COLUMN mail_review_lease, DROP COLUMN mail_waiting;
