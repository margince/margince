SET LOCAL lock_timeout = '3s';
DROP TRIGGER zz_invalidate_original_mail_context ON public.activity;
DROP FUNCTION public.invalidate_original_mail_context();
ALTER TABLE public.activity DROP COLUMN original_mail_context;
