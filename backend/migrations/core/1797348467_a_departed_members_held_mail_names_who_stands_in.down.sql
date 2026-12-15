SET LOCAL lock_timeout = '3s';

ALTER TABLE app_user DROP COLUMN IF EXISTS mail_standin_user_id;
