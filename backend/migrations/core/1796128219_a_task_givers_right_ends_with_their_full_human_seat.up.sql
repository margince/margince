-- SPDX-License-Identifier: BUSL-1.1
-- SPDX-FileCopyrightText: 2026 Gradion

SET LOCAL lock_timeout = '2s';

-- A link moved onto another record drops its giver, even when the same
-- statement names a giver: no giver was ever checked against the new record.
CREATE OR REPLACE FUNCTION activity_link_drops_work_right_on_retarget() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.work_given_by IS NOT NULL
     AND (NEW.contact_id IS DISTINCT FROM OLD.contact_id
       OR NEW.company_id IS DISTINCT FROM OLD.company_id
       OR NEW.deal_id IS DISTINCT FROM OLD.deal_id
       OR NEW.lead_id IS DISTINCT FROM OLD.lead_id
       OR NEW.project_id IS DISTINCT FROM OLD.project_id
       OR NEW.activity_id IS DISTINCT FROM OLD.activity_id) THEN
    NEW.work_given_by := NULL;
  END IF;
  RETURN NEW;
END;
$$;

-- A member who becomes an agent or a read seat can neither give nor hold the
-- work, so their stamps end then too, and a later full seat revives none.
DROP TRIGGER app_user_ends_work_right ON app_user;
CREATE TRIGGER app_user_ends_work_right
    AFTER UPDATE OF status, archived_at, is_agent, seat_type ON app_user
    FOR EACH ROW WHEN ((NEW.status <> 'active' OR NEW.archived_at IS NOT NULL
                     OR NEW.is_agent OR NEW.seat_type = 'read')
                   AND (OLD.status IS DISTINCT FROM NEW.status OR OLD.archived_at IS DISTINCT FROM NEW.archived_at
                     OR OLD.is_agent IS DISTINCT FROM NEW.is_agent OR OLD.seat_type IS DISTINCT FROM NEW.seat_type))
    EXECUTE FUNCTION app_user_ends_work_right();
