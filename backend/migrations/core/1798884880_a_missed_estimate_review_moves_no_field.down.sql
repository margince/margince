SET LOCAL lock_timeout = '3s';

-- Reviews with no moved field stay on record. NOT VALID admits them, and the
-- narrow check then refuses any later write to one.
ALTER TABLE deal_correction
    DROP CONSTRAINT deal_correction_moves_something,
    ADD CONSTRAINT deal_correction_moves_something CHECK (cardinality(fields) > 0) NOT VALID;
