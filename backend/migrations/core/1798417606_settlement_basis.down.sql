SET LOCAL lock_timeout = '3s';

DROP FUNCTION keep_reply_settled_with_basis(uuid[], timestamptz[], bytea);
ALTER TABLE standing_line DROP COLUMN retry_after;
ALTER TABLE company_domain_disposition DROP COLUMN decided_at;
ALTER TABLE activity DROP COLUMN reply_settled_basis;
