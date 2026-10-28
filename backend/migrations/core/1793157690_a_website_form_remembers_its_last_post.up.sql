-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

-- A website form remembers when a post to it last landed as a lead or a note,
-- so the settings row can say whether the form works. The time is no edit of
-- the form: an update that changes only it leaves version and updated_at, so a
-- visitor's post never makes an administrator's open edit stale. Every other
-- update bumps them as before, an update that changes nothing included.
SET LOCAL lock_timeout = '3s';

ALTER TABLE web_form ADD COLUMN last_post_at timestamptz;

-- Last, because a statement after CREATE TRIGGER reads as a rewrite of every table.
DROP TRIGGER trg_web_form_updated ON web_form;
CREATE TRIGGER trg_web_form_updated
	BEFORE UPDATE ON web_form
	FOR EACH ROW
	WHEN (OLD.last_post_at IS NOT DISTINCT FROM NEW.last_post_at
	   OR (to_jsonb(OLD) - 'last_post_at') IS DISTINCT FROM (to_jsonb(NEW) - 'last_post_at'))
	EXECUTE FUNCTION set_updated_at_bump_version();
