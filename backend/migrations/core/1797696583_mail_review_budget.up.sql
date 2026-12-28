SET LOCAL lock_timeout = '3s';
ALTER TABLE public.capture_import ADD COLUMN mail_review_digest text;
