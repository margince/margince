SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION forget_home_reviews() RETURNS trigger LANGUAGE plpgsql AS $$DECLARE
    message_id uuid;
BEGIN
    IF TG_TABLE_NAME = 'passport' THEN
        DELETE FROM home_review WHERE user_id = OLD.on_behalf_of AND passport_id = OLD.id;
    ELSIF TG_TABLE_NAME = 'agent_standing_grant' THEN
        DELETE FROM home_review WHERE user_id = OLD.user_id AND passport_id = OLD.passport_id;
    ELSE
        LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE;
        -- The eraser binds these audits to the same locked message as the
        -- reporting barrier. Unmapped scrubs must still forget every plan.
        IF TG_TABLE_NAME = 'audit_log' THEN
            message_id := NEW.evidence->>'message_purge_id';
            IF NEW.entity_type = 'activity' AND NEW.evidence->>'purge_reason' = 'hidden_noise' THEN
                message_id := NEW.entity_id;
            END IF;
            IF NEW.action = 'erase' AND message_id IS NOT NULL AND
              ((NEW.entity_type = 'activity' AND message_id = NEW.entity_id)
                OR NEW.entity_type = 'attachment') THEN
                PERFORM bump_home_day_version_all();
                -- A task or transcript can carry words from a source outside
                -- the visible history. UNION also terminates a cyclic chain.
                WITH RECURSIVE affected(id) AS (
                    SELECT message_id
                    UNION
                    SELECT a.id FROM activity a JOIN affected p ON p.id = a.source_activity_id
                )
                DELETE FROM home_review
                 WHERE jsonb_typeof(result->'activity_sources') IS DISTINCT FROM 'object'
                    OR (result->'activity_sources') ?| ARRAY(SELECT id::text FROM affected)
                    OR (result->>'UsedTools' = 'true' AND (
                        jsonb_typeof(result->'reads') IS DISTINCT FROM 'array'
                        OR result->'reads' = '[]'::jsonb
                        OR result->'reads' @? '$[*] ? (@.Kind == "contact" || @.Kind == "company")'))
                    OR (result->'activity_sources') ? NEW.entity_id::text;
                RETURN NULL;
            END IF;
            PERFORM bump_home_access_version();
        END IF;
        DELETE FROM home_review;
    END IF;
    RETURN NULL;
END$$;

-- A statement can match no rows, including the losing half of an upsert.
-- Transition tables keep the counter at one advance per nonempty batch.
CREATE FUNCTION home_access_on_changes() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
    IF EXISTS (SELECT FROM changed_rows) THEN
        PERFORM bump_home_access_version();
    END IF;
    RETURN NULL;
END;
$$;

DROP TRIGGER home_day_version_fence_audience_member ON activity_audience_member;
CREATE TRIGGER home_day_version_fence_audience_member AFTER DELETE ON activity_audience_member
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
CREATE TRIGGER home_day_version_fence_audience_member_update AFTER UPDATE ON activity_audience_member
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_fence_link_removed ON activity_link;
CREATE TRIGGER home_day_version_fence_link_removed AFTER DELETE ON activity_link
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_fence_identity ON app_user;
CREATE TRIGGER home_day_version_fence_identity AFTER UPDATE OF merged_into_user_id, email_domain_folded ON app_user
    FOR EACH ROW WHEN (OLD.merged_into_user_id IS DISTINCT FROM NEW.merged_into_user_id OR OLD.email_domain_folded IS DISTINCT FROM NEW.email_domain_folded) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_capture_import_removed ON capture_import;
CREATE TRIGGER home_day_version_fence_capture_import_removed AFTER DELETE ON capture_import
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_fence_company_domain_removed ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain_removed AFTER DELETE ON company_domain
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_contact_consent ON contact_consent;
CREATE TRIGGER home_day_version_contact_consent AFTER INSERT ON contact_consent
    REFERENCING NEW TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
CREATE TRIGGER home_day_version_contact_consent_delete AFTER DELETE ON contact_consent
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
CREATE TRIGGER home_day_version_contact_consent_update AFTER UPDATE ON contact_consent
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_fence_record_grant ON record_grant;
CREATE TRIGGER home_day_version_fence_record_grant AFTER DELETE ON record_grant
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
CREATE TRIGGER home_day_version_fence_record_grant_update AFTER UPDATE ON record_grant
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_record_grant ON record_grant;
CREATE TRIGGER home_day_version_record_grant AFTER INSERT ON record_grant
    REFERENCING NEW TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_fence_authority ON report_projection_fence;
CREATE TRIGGER home_day_version_fence_authority AFTER UPDATE OF generation ON report_projection_fence
    FOR EACH ROW WHEN (OLD.generation IS DISTINCT FROM NEW.generation) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_team_membership_moved ON team_membership;
CREATE TRIGGER home_day_version_fence_team_membership_moved AFTER UPDATE OF team_id, user_id ON team_membership
    FOR EACH ROW WHEN (OLD.team_id IS DISTINCT FROM NEW.team_id OR OLD.user_id IS DISTINCT FROM NEW.user_id) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_team_membership_removed ON team_membership;
CREATE TRIGGER home_day_version_fence_team_membership_removed AFTER DELETE ON team_membership
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
DROP TRIGGER home_day_version_fence_workspace_domain_removed ON workspace_email_domain;
CREATE TRIGGER home_day_version_fence_workspace_domain_removed AFTER DELETE ON workspace_email_domain
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();

-- Preserve the before-statement lock order with report publication. An empty
-- statement must not change the generation or wipe every reader's review.
CREATE OR REPLACE FUNCTION advance_report_projection_authority() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
    PERFORM singleton FROM report_projection_fence WHERE singleton FOR UPDATE;
    RETURN NULL;
END;
$$;

CREATE FUNCTION advance_changed_authority() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
    IF TG_LEVEL = 'STATEMENT' THEN
        IF NOT EXISTS (SELECT FROM changed_rows) THEN
            RETURN NULL;
        END IF;
    END IF;
    UPDATE report_projection_fence SET generation = generation + 1 WHERE singleton;
    RETURN NULL;
END;
$$;

CREATE TRIGGER changed_authority_app_user_update AFTER UPDATE OF status, archived_at, seat_type, is_agent ON app_user
    FOR EACH ROW WHEN (OLD.status IS DISTINCT FROM NEW.status OR OLD.archived_at IS DISTINCT FROM NEW.archived_at OR OLD.seat_type IS DISTINCT FROM NEW.seat_type OR OLD.is_agent IS DISTINCT FROM NEW.is_agent) EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_app_user_delete AFTER DELETE ON app_user
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_field_mask_insert AFTER INSERT ON field_mask
    REFERENCING NEW TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_field_mask_delete AFTER DELETE ON field_mask
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_field_mask_update AFTER UPDATE ON field_mask
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_role_insert AFTER INSERT ON role
    REFERENCING NEW TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_role_delete AFTER DELETE ON role
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_role_update AFTER UPDATE ON role
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_role_assignment_insert AFTER INSERT ON role_assignment
    REFERENCING NEW TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_role_assignment_delete AFTER DELETE ON role_assignment
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_role_assignment_update AFTER UPDATE ON role_assignment
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_team_update AFTER UPDATE OF archived_at ON team
    FOR EACH ROW WHEN (OLD.archived_at IS DISTINCT FROM NEW.archived_at) EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_team_delete AFTER DELETE ON team
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_team_membership_insert AFTER INSERT ON team_membership
    REFERENCING NEW TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_team_membership_delete AFTER DELETE ON team_membership
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
CREATE TRIGGER changed_authority_team_membership_update AFTER UPDATE ON team_membership
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION advance_changed_authority();
