-- The arrays come back empty, so a binary that still reads them shows every
-- read with no proposals. The lists stay in the keyed tables; refilling the
-- arrays from them would be a rewrite of every read.
SET LOCAL lock_timeout = '3s';

ALTER TABLE site_read ADD COLUMN proposal_ids uuid[] NOT NULL DEFAULT '{}';
ALTER TABLE transcript_read ADD COLUMN proposal_ids uuid[] NOT NULL DEFAULT '{}';
