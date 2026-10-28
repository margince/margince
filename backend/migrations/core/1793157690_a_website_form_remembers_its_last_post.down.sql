-- Reverses 1793157690.
SET LOCAL lock_timeout = '3s';

DROP TRIGGER trg_web_form_updated ON web_form;
ALTER TABLE web_form DROP COLUMN IF EXISTS last_post_at;
CREATE TRIGGER trg_web_form_updated
	BEFORE UPDATE ON web_form
	FOR EACH ROW EXECUTE FUNCTION set_updated_at_bump_version();
