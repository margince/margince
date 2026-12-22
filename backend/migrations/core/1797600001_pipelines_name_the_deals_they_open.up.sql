SET LOCAL lock_timeout = '3s';
ALTER TABLE pipeline ADD COLUMN IF NOT EXISTS deal_name_template text;
