-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '2s';

DROP TRIGGER app_user_ends_work_right ON app_user;
CREATE TRIGGER app_user_ends_work_right
    AFTER UPDATE OF status, archived_at ON app_user
    FOR EACH ROW WHEN ((NEW.status <> 'active' OR NEW.archived_at IS NOT NULL)
                   AND (OLD.status IS DISTINCT FROM NEW.status OR OLD.archived_at IS DISTINCT FROM NEW.archived_at))
    EXECUTE FUNCTION app_user_ends_work_right();

CREATE OR REPLACE FUNCTION activity_link_drops_work_right_on_retarget() RETURNS trigger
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
