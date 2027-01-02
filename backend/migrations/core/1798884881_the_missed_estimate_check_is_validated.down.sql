-- Put the check back present and unvalidated, as this migration found it.
-- Postgres has no ALTER that un-validates, so it is dropped and re-added.
SET LOCAL lock_timeout = '3s';

ALTER TABLE deal_correction
    DROP CONSTRAINT deal_correction_moves_something,
    ADD CONSTRAINT deal_correction_moves_something
        CHECK (cardinality(fields) > 0 OR correction = 'downgrade_and_review') NOT VALID;
