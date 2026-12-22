SET LOCAL lock_timeout = '3s';

ALTER TABLE lead_manual_signal
    DROP CONSTRAINT lead_manual_signal_factor_check,
    ADD CONSTRAINT lead_manual_signal_factor_check
    CHECK (factor IN ('web_traffic', 'employees', 'budget_hint', 'buyer_evidence')) NOT VALID;
