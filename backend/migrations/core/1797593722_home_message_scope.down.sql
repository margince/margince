SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION forget_home_reviews() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
    IF TG_TABLE_NAME = 'passport' THEN
        DELETE FROM home_review WHERE user_id = OLD.on_behalf_of AND passport_id = OLD.id;
    ELSIF TG_TABLE_NAME = 'agent_standing_grant' THEN
        DELETE FROM home_review WHERE user_id = OLD.user_id AND passport_id = OLD.passport_id;
    ELSE
        LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE;
        -- Only the single-message mail sweeps have a bounded subject. Keep
        -- the access fence so the worker still verifies facts and tool reads.
        IF TG_TABLE_NAME = 'audit_log' THEN
            IF NEW.action = 'erase' AND NEW.entity_type = 'activity'
               AND NEW.evidence->>'purge_reason' IN ('personal_verdict','hidden_noise') THEN
                PERFORM bump_home_day_version_all();
                DELETE FROM home_review
                 WHERE jsonb_typeof(result->'activity_sources') IS DISTINCT FROM 'object'
                    OR (result->'activity_sources') ? NEW.entity_id::text;
                RETURN NULL;
            END IF;
            PERFORM bump_home_access_version();
        END IF;
        DELETE FROM home_review;
    END IF;
    RETURN NULL;
END$$;

DROP TRIGGER home_day_version_fence_audience_member ON activity_audience_member;
DROP TRIGGER home_day_version_fence_audience_member_update ON activity_audience_member;
CREATE TRIGGER home_day_version_fence_audience_member AFTER DELETE OR UPDATE ON activity_audience_member FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_link_removed ON activity_link;
CREATE TRIGGER home_day_version_fence_link_removed AFTER DELETE ON activity_link FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_identity ON app_user;
CREATE TRIGGER home_day_version_fence_identity AFTER UPDATE OF merged_into_user_id, email_domain_folded ON app_user FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_capture_import_removed ON capture_import;
CREATE TRIGGER home_day_version_fence_capture_import_removed AFTER DELETE ON capture_import FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_company_domain_removed ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain_removed AFTER DELETE ON company_domain FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_contact_consent ON contact_consent;
DROP TRIGGER home_day_version_contact_consent_delete ON contact_consent;
DROP TRIGGER home_day_version_contact_consent_update ON contact_consent;
CREATE TRIGGER home_day_version_contact_consent AFTER INSERT OR DELETE OR UPDATE ON contact_consent FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_record_grant ON record_grant;
DROP TRIGGER home_day_version_fence_record_grant_update ON record_grant;
CREATE TRIGGER home_day_version_fence_record_grant AFTER DELETE OR UPDATE ON record_grant FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_record_grant ON record_grant;
CREATE TRIGGER home_day_version_record_grant AFTER INSERT OR DELETE OR UPDATE ON record_grant FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_authority ON report_projection_fence;
CREATE TRIGGER home_day_version_fence_authority AFTER UPDATE OF generation ON report_projection_fence FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_team_membership_moved ON team_membership;
CREATE TRIGGER home_day_version_fence_team_membership_moved AFTER UPDATE OF team_id, user_id ON team_membership FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_team_membership_removed ON team_membership;
CREATE TRIGGER home_day_version_fence_team_membership_removed AFTER DELETE ON team_membership FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_workspace_domain_removed ON workspace_email_domain;
CREATE TRIGGER home_day_version_fence_workspace_domain_removed AFTER DELETE ON workspace_email_domain FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP FUNCTION home_access_on_changes();
DROP TRIGGER changed_authority_app_user_update ON app_user;
DROP TRIGGER changed_authority_app_user_delete ON app_user;
DROP TRIGGER changed_authority_field_mask_insert ON field_mask;
DROP TRIGGER changed_authority_field_mask_delete ON field_mask;
DROP TRIGGER changed_authority_field_mask_update ON field_mask;
DROP TRIGGER changed_authority_role_insert ON role;
DROP TRIGGER changed_authority_role_delete ON role;
DROP TRIGGER changed_authority_role_update ON role;
DROP TRIGGER changed_authority_role_assignment_insert ON role_assignment;
DROP TRIGGER changed_authority_role_assignment_delete ON role_assignment;
DROP TRIGGER changed_authority_role_assignment_update ON role_assignment;
DROP TRIGGER changed_authority_team_update ON team;
DROP TRIGGER changed_authority_team_delete ON team;
DROP TRIGGER changed_authority_team_membership_insert ON team_membership;
DROP TRIGGER changed_authority_team_membership_delete ON team_membership;
DROP TRIGGER changed_authority_team_membership_update ON team_membership;
DROP FUNCTION advance_changed_authority();
CREATE OR REPLACE FUNCTION advance_report_projection_authority() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 UPDATE report_projection_fence SET generation=generation+1 WHERE singleton;
 RETURN NULL;
END;
$$;
