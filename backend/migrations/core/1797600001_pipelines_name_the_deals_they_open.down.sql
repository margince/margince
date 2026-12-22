SET LOCAL lock_timeout = '3s';
ALTER TABLE pipeline DROP COLUMN IF EXISTS deal_name_template;
