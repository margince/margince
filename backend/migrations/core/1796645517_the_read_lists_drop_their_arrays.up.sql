-- pgmigrate:after-data-task core/1795796173_read_proposals_keyed
-- Drops the proposal_ids arrays once the read proposals task has copied every
-- older list into site_read_proposal and transcript_read_proposal, which the
-- readers already read.
SET LOCAL lock_timeout = '3s';

ALTER TABLE site_read DROP COLUMN proposal_ids;
ALTER TABLE transcript_read DROP COLUMN proposal_ids;
