SET LOCAL lock_timeout = '3s';

-- The column's own down file drops the constraint. Here it only counts as
-- unchecked again.
ALTER TABLE web_form DROP CONSTRAINT web_form_one_destination;
ALTER TABLE web_form ADD CONSTRAINT web_form_one_destination
    CHECK (num_nonnulls(owner_id, claim_team_id) <= 1) NOT VALID;
