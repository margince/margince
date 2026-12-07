-- The arrays come back empty: the keyed tables hold each list, and refilling
-- the arrays from them would be a rewrite of every read.
SET LOCAL lock_timeout = '3s';

ALTER TABLE site_read ADD COLUMN proposal_ids uuid[] NOT NULL DEFAULT '{}';
ALTER TABLE transcript_read ADD COLUMN proposal_ids uuid[] NOT NULL DEFAULT '{}';
