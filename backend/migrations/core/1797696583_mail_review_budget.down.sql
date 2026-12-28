SET LOCAL lock_timeout = '3s';
ALTER TABLE public.capture_import DROP COLUMN mail_review_digest;
