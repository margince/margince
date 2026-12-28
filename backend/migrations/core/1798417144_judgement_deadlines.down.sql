SET LOCAL lock_timeout = '3s';

DROP TRIGGER delivery_clears_reply_settled ON comms_outbound;
DROP FUNCTION delivery_clears_reply_settled();
ALTER TABLE deal_move_dismissal DROP COLUMN dismissed_at;
ALTER TABLE activity_sales_state DROP COLUMN set_at;
ALTER TABLE activity DROP COLUMN owed_verdict_retried_at;
