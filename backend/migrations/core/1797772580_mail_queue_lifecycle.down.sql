SET LOCAL lock_timeout = '3s';
DROP TRIGGER reschedule_pending_mail ON public.activity;
DROP FUNCTION public.reschedule_pending_mail();
UPDATE public.capture_import SET mail_due_at = now() WHERE mail_waiting;
ALTER TABLE public.capture_import DROP COLUMN mail_review_lease, DROP COLUMN mail_waiting;
