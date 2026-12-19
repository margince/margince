SET LOCAL lock_timeout = '3s';

CREATE FUNCTION home_review_depends_on(review jsonb, sources text[]) RETURNS boolean
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_typeof(review->'activity_sources') IS DISTINCT FROM 'object'
        OR (review->'activity_sources') ?| sources
        OR (review->>'UsedTools' = 'true' AND (
            jsonb_typeof(review->'reads') IS DISTINCT FROM 'array'
            OR review->'reads' = '[]'::jsonb
            OR review->'reads' @? '$[*] ? (@.Kind == "contact" || @.Kind == "company")'))
$$;

CREATE OR REPLACE FUNCTION forget_home_reviews() RETURNS trigger LANGUAGE plpgsql AS $$DECLARE
    message_id uuid;
    erased_id uuid;
    affected_ids text[];
BEGIN
    IF TG_TABLE_NAME = 'passport' THEN
        DELETE FROM home_review WHERE user_id = OLD.on_behalf_of AND passport_id = OLD.id;
    ELSIF TG_TABLE_NAME = 'agent_standing_grant' THEN
        DELETE FROM home_review WHERE user_id = OLD.user_id AND passport_id = OLD.passport_id;
    ELSE
        IF TG_NAME = 'home_review_mail_audience' THEN
            -- Serialize against publication at commit. Never wait behind a
            -- publisher or another classifier while holding a message lock.
            BEGIN
                LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE NOWAIT;
            EXCEPTION WHEN lock_not_available THEN
                PERFORM bump_home_access_version();
                RETURN NULL;
            END;
        ELSE
            LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE;
        END IF;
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
                erased_id := NEW.entity_id;
            ELSE
                message_id := NULL;
                PERFORM bump_home_access_version();
            END IF;
        ELSIF TG_NAME = 'home_review_mail_audience' THEN
            message_id := NEW.id;
        END IF;
        IF message_id IS NOT NULL THEN
            PERFORM bump_home_day_version_all();
            -- A task or transcript can carry words from a source outside
            -- the visible history. UNION also terminates a cyclic chain.
            WITH RECURSIVE affected(id) AS (
                SELECT message_id
                UNION
                SELECT a.id FROM activity a JOIN affected p ON p.id = a.source_activity_id
            )
            SELECT array_agg(id::text) INTO affected_ids FROM affected;
            IF TG_NAME = 'home_review_mail_audience' THEN
                -- The old cursor is stale. Without an access proof only the
                -- verifier can reuse the advice, including untracked reads.
                UPDATE home_review SET result = result - 'Access'
                 WHERE result ? 'Access' AND home_review_depends_on(result, affected_ids);
            ELSE
                DELETE FROM home_review
                 WHERE home_review_depends_on(result, array_append(affected_ids, erased_id::text));
            END IF;
            RETURN NULL;
        END IF;
        DELETE FROM home_review;
    END IF;
    RETURN NULL;
END$$;

-- The ordinary activity trigger already raises the assignee and linked owners.
-- A wider audience cannot withdraw a participant's access. A narrower one
-- must check advice derived from that message, including through a task.
CREATE CONSTRAINT TRIGGER home_review_mail_audience AFTER UPDATE ON activity
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
    WHEN (OLD.kind = 'email' AND NEW.kind = 'email'
          AND OLD.audience = 'workspace' AND NEW.audience = 'participants')
    EXECUTE FUNCTION forget_home_reviews();

DROP TRIGGER home_day_version_fence_activity_reach ON activity;
CREATE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience
    AND NOT (old.kind = 'email' AND new.kind = 'email'
        AND old.audience IN ('workspace','participants') AND new.audience IN ('workspace','participants')))
    OR (old.internal_mail_authorization IS DISTINCT FROM new.internal_mail_authorization)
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

DROP TRIGGER home_day_version_fence_contact_reach ON contact;
CREATE TRIGGER home_day_version_fence_contact_reach AFTER UPDATE ON contact FOR EACH ROW
    WHEN (OLD.owner_id IS DISTINCT FROM NEW.owner_id
          OR (OLD.visibility IS DISTINCT FROM NEW.visibility AND NEW.visibility <> 'workspace')
          OR (OLD.archived_at IS NULL AND NEW.archived_at IS NOT NULL))
    EXECUTE FUNCTION home_day_version_everyone();

DROP TRIGGER home_day_version_fence_company_reach ON company;
CREATE TRIGGER home_day_version_fence_company_reach AFTER UPDATE ON company FOR EACH ROW
    WHEN (OLD.owner_id IS DISTINCT FROM NEW.owner_id
          OR (OLD.visibility IS DISTINCT FROM NEW.visibility AND NEW.visibility <> 'workspace')
          OR OLD.is_anchor IS DISTINCT FROM NEW.is_anchor
          OR (OLD.archived_at IS NULL AND NEW.archived_at IS NOT NULL))
    EXECUTE FUNCTION home_day_version_everyone();
