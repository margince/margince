-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '2s';

-- The member who could change the record this link points at when the task was
-- assigned or handed over. While the task is open and assigned, its assignee
-- may change that record. NULL grants nothing.
ALTER TABLE activity_link ADD COLUMN work_given_by uuid;
ALTER TABLE activity_link ADD CONSTRAINT activity_link_work_given_by_fkey
    FOREIGN KEY (work_given_by) REFERENCES app_user(id) ON DELETE SET NULL (work_given_by) NOT VALID;

-- A link moved onto another record, as a merge does, was never checked against
-- its giver for that record, so the right does not move with it.
CREATE FUNCTION activity_link_drops_work_right_on_retarget() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.work_given_by IS NOT NULL
     AND (NEW.contact_id IS DISTINCT FROM OLD.contact_id
       OR NEW.company_id IS DISTINCT FROM OLD.company_id
       OR NEW.deal_id IS DISTINCT FROM OLD.deal_id
       OR NEW.lead_id IS DISTINCT FROM OLD.lead_id
       OR NEW.project_id IS DISTINCT FROM OLD.project_id
       OR NEW.activity_id IS DISTINCT FROM OLD.activity_id)
     AND NEW.work_given_by IS NOT DISTINCT FROM OLD.work_given_by THEN
    NEW.work_given_by := NULL;
  END IF;
  RETURN NEW;
END;
$$;

CREATE TRIGGER activity_link_drops_work_right_on_retarget
    BEFORE UPDATE ON activity_link
    FOR EACH ROW EXECUTE FUNCTION activity_link_drops_work_right_on_retarget();

-- A task that is completed, reopened, archived, restored or reassigned ends the
-- right its giver stored. A revived task grants nothing until it is handed over
-- again, and the new giver stores theirs afterwards.
CREATE FUNCTION activity_ends_work_right() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  UPDATE activity_link SET work_given_by = NULL
   WHERE activity_id = NEW.id AND work_given_by IS NOT NULL;
  RETURN NULL;
END;
$$;

CREATE TRIGGER activity_ends_work_right
    AFTER UPDATE OF assignee_id, is_done, archived_at ON activity
    FOR EACH ROW WHEN (OLD.assignee_id IS DISTINCT FROM NEW.assignee_id
                    OR OLD.is_done IS DISTINCT FROM NEW.is_done
                    OR OLD.archived_at IS DISTINCT FROM NEW.archived_at)
    EXECUTE FUNCTION activity_ends_work_right();

-- A member who stops being live ends the right of every task they hold and of
-- every task they gave, so reactivating them does not revive either.
CREATE FUNCTION app_user_ends_work_right() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  UPDATE activity_link l SET work_given_by = NULL
    FROM activity a
   WHERE a.id = l.activity_id AND a.assignee_id = NEW.id AND l.work_given_by IS NOT NULL;
  UPDATE activity_link SET work_given_by = NULL WHERE work_given_by = NEW.id;
  RETURN NULL;
END;
$$;

CREATE TRIGGER app_user_ends_work_right
    AFTER UPDATE OF status, archived_at ON app_user
    FOR EACH ROW WHEN ((NEW.status <> 'active' OR NEW.archived_at IS NOT NULL)
                   AND (OLD.status IS DISTINCT FROM NEW.status OR OLD.archived_at IS DISTINCT FROM NEW.archived_at))
    EXECUTE FUNCTION app_user_ends_work_right();
