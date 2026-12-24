SET LOCAL lock_timeout = '3s';

-- A form's new leads can wait for several named colleagues. The first to keep a
-- lead or hand it on settles it.
ALTER TABLE web_form ADD COLUMN claimant_ids uuid[] NOT NULL DEFAULT '{}';
-- When the form last stopped leaving its leads to several colleagues. A single
-- owner named since is offered the leads from before that nobody took.
ALTER TABLE web_form ADD COLUMN handed_out_until timestamptz;
ALTER TABLE web_form ADD CONSTRAINT web_form_one_destination_of_three
    CHECK (num_nonnulls(owner_id, claim_team_id, NULLIF(claimant_ids, '{}')) <= 1) NOT VALID;

-- refuse_retired_member_work for a column that names several members.
CREATE FUNCTION refuse_retired_members_work() RETURNS trigger LANGUAGE plpgsql AS $$DECLARE
    retired boolean;
BEGIN
    SELECT bool_or(held.gone) INTO retired FROM (
        SELECT removed_at IS NOT NULL AS gone FROM app_user
        WHERE id IN (SELECT named::uuid FROM jsonb_array_elements_text(to_jsonb(NEW)->TG_ARGV[0]) AS named)
        ORDER BY id FOR KEY SHARE) held;
    IF retired THEN
        RAISE EXCEPTION 'A retired member cannot receive active work'
            USING ERRCODE = '23514', CONSTRAINT = 'member_work_reference_retired';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER web_form_claimant_ids_retirement_guard BEFORE INSERT OR UPDATE ON web_form
    FOR EACH ROW WHEN (NEW.claimant_ids IS NOT NULL AND (NEW.archived_at IS NULL AND NEW.state = 'active'))
    EXECUTE FUNCTION refuse_retired_members_work('claimant_ids');
