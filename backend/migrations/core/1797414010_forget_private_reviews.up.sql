SET LOCAL lock_timeout = '3s';

-- A reason can mention a record opened by a tool. The projection has no
-- complete list of those records, so an erasure discards all private plans.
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

DROP TRIGGER IF EXISTS forget_home_on_scrub ON audit_log;
CREATE TRIGGER forget_home_on_scrub AFTER INSERT ON audit_log
    FOR EACH ROW WHEN (NEW.action IN ('erase','anonymize','restrict')) EXECUTE FUNCTION forget_home_reviews();

DROP TRIGGER IF EXISTS forget_home_on_authority ON report_projection_fence;
CREATE TRIGGER forget_home_on_authority AFTER UPDATE ON report_projection_fence
    FOR EACH ROW EXECUTE FUNCTION forget_home_reviews();

DROP TRIGGER IF EXISTS forget_home_on_revocation ON passport;
CREATE TRIGGER forget_home_on_revocation AFTER UPDATE OF revoked_at, expires_at ON passport
    FOR EACH ROW WHEN (NEW.revoked_at IS NOT NULL OR NEW.expires_at <= now()) EXECUTE FUNCTION forget_home_reviews();

DROP TRIGGER IF EXISTS forget_home_on_withdrawal ON agent_standing_grant;
CREATE TRIGGER forget_home_on_withdrawal AFTER UPDATE ON agent_standing_grant
    FOR EACH ROW WHEN (OLD.agent_spec = 'home_review' AND OLD.passport_id IS DISTINCT FROM NEW.passport_id)
    EXECUTE FUNCTION forget_home_reviews();
