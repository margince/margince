SET LOCAL lock_timeout = '3s';

LOCK TABLE lead_manual_signal IN SHARE ROW EXCLUSIVE MODE;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM lead_manual_signal WHERE factor = 'buyer_evidence') THEN
        RAISE EXCEPTION 'Cannot downgrade while leads hold buyer evidence';
    END IF;
END $$;

ALTER TABLE lead_manual_signal RENAME CONSTRAINT lead_manual_signal_factor_check TO lead_manual_signal_factor_expanded;
ALTER TABLE lead_manual_signal
    ADD CONSTRAINT lead_manual_signal_factor_check
    CHECK (factor IN ('web_traffic', 'employees', 'budget_hint')) NOT VALID;
