SET LOCAL lock_timeout = '3s';

ALTER TABLE lead_manual_signal VALIDATE CONSTRAINT lead_manual_signal_factor_expanded;
ALTER TABLE lead_manual_signal DROP CONSTRAINT lead_manual_signal_factor_check;
ALTER TABLE lead_manual_signal RENAME CONSTRAINT lead_manual_signal_factor_expanded TO lead_manual_signal_factor_check;
