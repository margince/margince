-- A close-date estimate that ran out is not replaced. The owner is asked
-- instead, and that review is recorded with no moved field. Every existing row
-- already holds the narrower check, so it is added without a scan; the next
-- migration validates it.
SET LOCAL lock_timeout = '3s';

ALTER TABLE deal_correction
    DROP CONSTRAINT deal_correction_moves_something,
    ADD CONSTRAINT deal_correction_moves_something
        CHECK (cardinality(fields) > 0 OR correction = 'downgrade_and_review') NOT VALID;
