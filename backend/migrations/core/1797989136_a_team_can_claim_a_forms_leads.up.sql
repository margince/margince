SET LOCAL lock_timeout = '3s';

-- A form's new leads go to one owner, or wait for a team member to claim them.
ALTER TABLE web_form ADD COLUMN claim_team_id uuid REFERENCES team (id) ON DELETE RESTRICT;
ALTER TABLE web_form ADD CONSTRAINT web_form_one_destination
    CHECK (num_nonnulls(owner_id, claim_team_id) <= 1);

CREATE INDEX idx_web_form_claim_team ON web_form (claim_team_id) WHERE claim_team_id IS NOT NULL;
