SET LOCAL lock_timeout = '3s';

DROP TRIGGER web_form_claimant_ids_retirement_guard ON web_form;
DROP FUNCTION refuse_retired_members_work();
ALTER TABLE web_form DROP COLUMN handed_out_until;
ALTER TABLE web_form DROP COLUMN claimant_ids;
