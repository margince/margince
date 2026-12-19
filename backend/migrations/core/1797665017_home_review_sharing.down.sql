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

DROP TRIGGER home_review_mail_audience ON activity;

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

DROP TRIGGER IF EXISTS home_day_version_fence_contact_reach ON contact;
CREATE TRIGGER home_day_version_fence_contact_reach AFTER UPDATE ON contact FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR (old.visibility IS DISTINCT FROM new.visibility) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();

DROP TRIGGER IF EXISTS home_day_version_fence_company_reach ON company;
CREATE TRIGGER home_day_version_fence_company_reach AFTER UPDATE ON company FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR (old.visibility IS DISTINCT FROM new.visibility) OR (old.is_anchor IS DISTINCT FROM new.is_anchor) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();

DROP FUNCTION home_review_depends_on(jsonb, text[]);
