SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_review_mail_audience ON activity;
DROP FUNCTION queue_home_review_mail();
DROP TABLE home_review_pending_mail;
DROP TRIGGER home_review_stamp ON home_review;
DROP FUNCTION stamp_home_review();
DROP FUNCTION home_review_proof(jsonb);
ALTER TABLE home_review DROP COLUMN proof;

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
        -- The mail trigger runs at commit, after the classifier has written
        -- its batch. Let any publisher finish before choosing affected rows.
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

CREATE CONSTRAINT TRIGGER home_review_mail_audience AFTER UPDATE ON activity
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
    WHEN (OLD.kind = 'email' AND NEW.kind = 'email'
          AND OLD.audience = 'workspace' AND NEW.audience = 'participants')
    EXECUTE FUNCTION forget_home_reviews();
