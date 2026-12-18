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
