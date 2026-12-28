SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE TRIGGER home_read_fence_scrub AFTER INSERT ON audit_log
FOR EACH ROW WHEN (NEW.action IN ('erase', 'anonymize', 'restrict'))
EXECUTE FUNCTION advance_home_read_fence();

CREATE OR REPLACE TRIGGER forget_home_on_scrub AFTER INSERT ON audit_log
FOR EACH ROW WHEN (NEW.action IN ('erase', 'anonymize', 'restrict'))
EXECUTE FUNCTION forget_home_reviews();

CREATE OR REPLACE TRIGGER scrub_home_priority_order AFTER INSERT ON audit_log
FOR EACH ROW WHEN (NEW.action IN ('erase', 'anonymize', 'restrict'))
EXECUTE FUNCTION scrub_home_priority_order();

DROP FUNCTION home_scrub_required(text, text, text, jsonb);

CREATE OR REPLACE FUNCTION forget_home_reviews() RETURNS trigger LANGUAGE plpgsql AS $$DECLARE
    message_id uuid;
    erased_id uuid;
    affected_ids text[];
    messages uuid[];
BEGIN
    IF TG_TABLE_NAME = 'passport' THEN
        DELETE FROM home_review WHERE user_id = OLD.on_behalf_of AND passport_id = OLD.id;
    ELSIF TG_TABLE_NAME = 'agent_standing_grant' THEN
        DELETE FROM home_review WHERE user_id = OLD.user_id AND passport_id = OLD.passport_id;
    ELSE
        -- The first deferred event drains the transaction, including changes
        -- from earlier statements. Later events have no work or lock to take.
        IF TG_TABLE_NAME = 'home_review_pending_mail' THEN
            WITH pending AS (
                DELETE FROM home_review_pending_mail WHERE xact = NEW.xact RETURNING home_review_pending_mail.message_id
            )
            SELECT array_agg(pending.message_id) INTO messages FROM pending;
            IF messages IS NULL THEN
                RETURN NULL;
            END IF;
        END IF;
        -- A publisher either finishes before this check or sees the new cursor.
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
                messages := ARRAY[message_id];
            ELSE
                PERFORM bump_home_access_version();
            END IF;
        END IF;
        IF messages IS NOT NULL THEN
            PERFORM bump_home_day_version_all();
            -- A task or transcript can carry words from a source outside
            -- the visible history. UNION also terminates a cyclic chain.
            WITH RECURSIVE affected(id) AS (
                SELECT unnest(messages)
                UNION
                SELECT a.id FROM activity a JOIN affected p ON p.id = a.source_activity_id
            )
            SELECT array_agg(id::text) INTO affected_ids FROM affected;
            IF TG_TABLE_NAME = 'home_review_pending_mail' THEN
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

CREATE OR REPLACE FUNCTION scrub_home_priority_order() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    message_id uuid;
    removed text[];
BEGIN
    IF NEW.entity_type IN ('activity','contact','company','lead','deal','project') AND NEW.entity_id IS NOT NULL THEN
        message_id := NEW.entity_id;
    ELSIF NEW.entity_type='attachment' AND NEW.evidence->>'message_purge_id' IS NOT NULL THEN
        message_id := NEW.evidence->>'message_purge_id';
    ELSE
        DELETE FROM home_priority_order;
        RETURN NULL;
    END IF;
    WITH RECURSIVE affected(id) AS (
        SELECT message_id
        UNION
        SELECT a.id FROM activity a JOIN affected p ON p.id=a.source_activity_id
    )
    SELECT array_append(array_agg(id::text),NEW.entity_id::text) INTO removed FROM affected;
    WITH remaining AS (
        SELECT p.user_id, jsonb_agg(c.item ORDER BY c.pos) FILTER (WHERE NOT EXISTS (
            SELECT FROM jsonb_array_elements_text(c.item->'refs') ref WHERE split_part(ref,':',2)=ANY(removed)
         ) AND NOT (coalesce(c.item->>'evidence','')=ANY(removed))
          AND NOT (split_part(coalesce(c.item->>'version',''),'/',2)=ANY(removed))) AS choices
        FROM home_priority_order p, jsonb_array_elements(p.choices) WITH ORDINALITY c(item,pos)
        GROUP BY p.user_id
    )
    UPDATE home_priority_order p SET choices=coalesce(r.choices,'[]')
      FROM remaining r WHERE p.user_id=r.user_id AND p.choices IS DISTINCT FROM coalesce(r.choices,'[]');
    RETURN NULL;
END$$;
