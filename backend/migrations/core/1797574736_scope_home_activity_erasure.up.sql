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

DROP TRIGGER forget_home_on_authority ON report_projection_fence;
CREATE TRIGGER forget_home_on_authority AFTER UPDATE ON report_projection_fence
    FOR EACH ROW
    WHEN (OLD.generation IS DISTINCT FROM NEW.generation)
    EXECUTE FUNCTION forget_home_reviews();

-- Keep the live read fence. The erasure trigger advances the content or
-- access counter together with the corresponding review deletion.
DROP TRIGGER home_day_version_fence_scrub ON audit_log;
DROP TRIGGER home_day_version_fence_authority ON report_projection_fence;
CREATE TRIGGER home_day_version_fence_authority AFTER UPDATE OF generation ON report_projection_fence
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();

-- The erasure audit covers the archive written with an erasure marker.
DROP TRIGGER home_day_version_fence_activity_reach ON activity;
CREATE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience)
    OR ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL))
    OR (old.archived_at IS NULL AND new.archived_at IS NOT NULL
    AND (new.system_text #>> '{subject,code}' IS DISTINCT FROM 'core.erased'
         OR old.system_text #>> '{subject,code}' IS NOT DISTINCT FROM 'core.erased'
         OR new.body IS NOT NULL OR new.raw IS NOT NULL))
    OR (old.assignee_id IS DISTINCT FROM new.assignee_id)
    OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague))
    OR (old.captured_by IS DISTINCT FROM new.captured_by)
    OR (old.source_system IS DISTINCT FROM new.source_system)
    OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id))) EXECUTE FUNCTION home_day_version_everyone();
