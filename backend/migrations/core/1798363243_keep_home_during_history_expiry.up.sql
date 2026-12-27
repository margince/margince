SET LOCAL lock_timeout = '3s';

-- Retention drops these copies independently of the live records Home reads.
-- Missing evidence and unknown erasures still require a scrub.
CREATE FUNCTION home_scrub_required(verb text, subject_type text, actor_kind text, proof jsonb)
RETURNS boolean LANGUAGE sql IMMUTABLE AS $$SELECT verb IN ('erase', 'anonymize', 'restrict') AND (
        verb = 'erase' AND actor_kind = 'system'
        AND subject_type IN ('deal_risk_day', 'report_edition', 'ai_call_payload', 'raw_capture')
        AND proof->>'retention_action' = 'erase' AND proof->>'policy' IS NOT NULL
    ) IS NOT TRUE
$$;

CREATE OR REPLACE TRIGGER home_read_fence_scrub AFTER INSERT ON audit_log
FOR EACH ROW WHEN (home_scrub_required(NEW.action, NEW.entity_type, NEW.actor_type, NEW.evidence))
EXECUTE FUNCTION advance_home_read_fence();

CREATE OR REPLACE TRIGGER forget_home_on_scrub AFTER INSERT ON audit_log
FOR EACH ROW WHEN (home_scrub_required(NEW.action, NEW.entity_type, NEW.actor_type, NEW.evidence))
EXECUTE FUNCTION forget_home_reviews();

CREATE OR REPLACE TRIGGER scrub_home_priority_order AFTER INSERT ON audit_log
FOR EACH ROW WHEN (home_scrub_required(NEW.action, NEW.entity_type, NEW.actor_type, NEW.evidence))
EXECUTE FUNCTION scrub_home_priority_order();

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
        -- Reviews predating the separate order need the save trigger before
        -- their text goes. Never recreate a choice already removed from an order.
        IF TG_TABLE_NAME <> 'home_review_pending_mail' THEN
            UPDATE home_review h SET cursor_hash = h.cursor_hash
             WHERE h.result ? 'continuity' AND NOT EXISTS (
                SELECT FROM home_priority_order o WHERE o.user_id = h.user_id
             );
        END IF;
        -- An activity can be erased by retention without a mailbox purge.
        IF TG_TABLE_NAME = 'audit_log' THEN
            message_id := NEW.evidence->>'message_purge_id';
            IF NEW.entity_type = 'activity' THEN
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
                -- Shared prose can quote any message in the prompt. Keep the dated
                -- order separately and never feed a scrubbed answer to the model.
                UPDATE home_review SET result = '{"scrubbed":true}', next_at = reviewed_at
                 WHERE result <> '{"scrubbed":true}'::jsonb AND home_review_depends_on(result, array_append(affected_ids, erased_id::text));
            END IF;
            RETURN NULL;
        END IF;
        UPDATE home_review SET result = '{"scrubbed":true}', next_at = reviewed_at
         WHERE result <> '{"scrubbed":true}'::jsonb;
    END IF;
    RETURN NULL;
END$$;

CREATE OR REPLACE FUNCTION scrub_home_priority_order() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    message_id uuid;
    removed text[];
BEGIN
    IF NEW.entity_type='attachment' AND NEW.evidence->>'message_purge_id' IS NOT NULL THEN
        message_id := NEW.evidence->>'message_purge_id';
    ELSE
        message_id := NEW.entity_id;
    END IF;
    IF message_id IS NULL THEN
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
