SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE FUNCTION forget_home_reviews() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN
    IF TG_TABLE_NAME = 'passport' THEN
        DELETE FROM home_review WHERE user_id = OLD.on_behalf_of AND passport_id = OLD.id;
    ELSIF TG_TABLE_NAME = 'agent_standing_grant' THEN
        DELETE FROM home_review WHERE user_id = OLD.user_id AND passport_id = OLD.passport_id;
    ELSE
        LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE;
        DELETE FROM home_review;
    END IF;
    RETURN NULL;
END$$;

DROP TRIGGER forget_home_on_authority ON report_projection_fence;
CREATE TRIGGER forget_home_on_authority AFTER UPDATE ON report_projection_fence
    FOR EACH ROW
    EXECUTE FUNCTION forget_home_reviews();

CREATE TRIGGER home_day_version_fence_scrub AFTER INSERT ON audit_log
    FOR EACH ROW WHEN (NEW.action IN ('erase','anonymize','restrict')) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER home_day_version_fence_authority ON report_projection_fence;
CREATE TRIGGER home_day_version_fence_authority AFTER UPDATE ON report_projection_fence
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();

DROP TRIGGER home_day_version_fence_activity_reach ON activity;
CREATE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience)
    OR ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL))
    OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL))
    OR (old.assignee_id IS DISTINCT FROM new.assignee_id)
    OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague))
    OR (old.captured_by IS DISTINCT FROM new.captured_by)
    OR (old.source_system IS DISTINCT FROM new.source_system)
    OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id))) EXECUTE FUNCTION home_day_version_everyone();
