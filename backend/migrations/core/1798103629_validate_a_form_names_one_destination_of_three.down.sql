SET LOCAL lock_timeout = '3s';

ALTER TABLE web_form ADD CONSTRAINT web_form_one_destination
    CHECK (num_nonnulls(owner_id, claim_team_id) <= 1) NOT VALID;
ALTER TABLE web_form DROP CONSTRAINT web_form_one_destination_of_three;
ALTER TABLE web_form ADD CONSTRAINT web_form_one_destination_of_three
    CHECK (num_nonnulls(owner_id, claim_team_id, NULLIF(claimant_ids, '{}')) <= 1) NOT VALID;
