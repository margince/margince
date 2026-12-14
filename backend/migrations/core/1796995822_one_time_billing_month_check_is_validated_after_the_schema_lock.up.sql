SET LOCAL lock_timeout = '3s';
ALTER TABLE deal_line_item VALIDATE CONSTRAINT deal_line_bills_in_month_check;
