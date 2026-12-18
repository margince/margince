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
                DELETE FROM home_review
                 WHERE jsonb_typeof(result->'activity_sources') IS DISTINCT FROM 'object'
                    OR (result->'activity_sources') ? NEW.entity_id::text;
                RETURN NULL;
            END IF;
        END IF;
        DELETE FROM home_review;
    END IF;
    RETURN NULL;
END$$;

DROP TRIGGER forget_home_on_authority ON report_projection_fence;
CREATE TRIGGER forget_home_on_authority AFTER UPDATE ON report_projection_fence
    FOR EACH ROW
    WHEN (OLD.generation IS DISTINCT FROM NEW.generation)
    EXECUTE FUNCTION forget_home_reviews();
