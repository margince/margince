SET LOCAL lock_timeout = '5s';

ALTER TABLE site_read VALIDATE CONSTRAINT site_read_outcome_shape;
ALTER TABLE company_technical_state VALIDATE CONSTRAINT company_technical_state_outcome_check;
