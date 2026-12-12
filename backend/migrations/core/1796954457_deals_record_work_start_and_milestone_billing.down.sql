SET LOCAL lock_timeout = '3s';
ALTER TABLE deal_line_item DROP COLUMN IF EXISTS bills_in_month;
ALTER TABLE deal DROP COLUMN IF EXISTS work_starts_on;
