SET LOCAL lock_timeout = '3s';

DELETE FROM deal_correction WHERE cardinality(fields) = 0;

ALTER TABLE deal_correction
    DROP CONSTRAINT deal_correction_moves_something,
    ADD CONSTRAINT deal_correction_moves_something CHECK (cardinality(fields) > 0) NOT VALID;
