SET LOCAL lock_timeout = '3s';
ALTER TABLE deal_line_item DROP CONSTRAINT deal_line_bills_in_month_check;
ALTER TABLE deal_line_item ADD CONSTRAINT deal_line_bills_in_month_check CHECK (bills_in_month IS NULL OR (bills_in_month >= 1 AND billing_model IS NOT DISTINCT FROM 'one_time')) NOT VALID;
