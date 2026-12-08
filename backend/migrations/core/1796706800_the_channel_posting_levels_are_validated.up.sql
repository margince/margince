-- Validates the three posting levels once the migration before this one moved
-- every milestones link to important.
SET LOCAL lock_timeout = '3s';

ALTER TABLE chat_link VALIDATE CONSTRAINT chat_link_verbosity_check;
