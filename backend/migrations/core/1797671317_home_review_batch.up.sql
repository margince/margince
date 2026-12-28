SET LOCAL lock_timeout = '3s';

ALTER TABLE home_review ADD COLUMN proof jsonb;

CREATE FUNCTION home_review_proof(review jsonb) RETURNS jsonb
LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT jsonb_build_object('Access',review->'Access','Advice',jsonb_typeof(review->'Decisions'->0)='object')
$$;

-- A cursor confirmation also fills the stamp on a review saved before upgrade.
CREATE FUNCTION stamp_home_review() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.proof := home_review_proof(NEW.result);
    RETURN NEW;
END$$;

CREATE TRIGGER home_review_stamp BEFORE INSERT OR UPDATE ON home_review
    FOR EACH ROW EXECUTE FUNCTION stamp_home_review();

CREATE TABLE home_review_pending_mail (
    xact xid8 NOT NULL DEFAULT pg_current_xact_id(),
    message_id uuid NOT NULL,
    PRIMARY KEY (xact, message_id)
) WITH (autovacuum_vacuum_scale_factor = 0.02, autovacuum_analyze_scale_factor = 0.02);
GRANT SELECT, INSERT, DELETE ON home_review_pending_mail TO margince_app;

CREATE FUNCTION queue_home_review_mail() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO home_review_pending_mail (message_id) VALUES (NEW.id) ON CONFLICT DO NOTHING;
    RETURN NULL;
END$$;

DROP TRIGGER home_review_mail_audience ON activity;
CREATE TRIGGER home_review_mail_audience AFTER UPDATE ON activity
    FOR EACH ROW
    WHEN (OLD.kind = 'email' AND NEW.kind = 'email'
          AND OLD.audience = 'workspace' AND NEW.audience = 'participants')
    EXECUTE FUNCTION queue_home_review_mail();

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

CREATE CONSTRAINT TRIGGER home_review_mail_at_commit AFTER INSERT ON home_review_pending_mail
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION forget_home_reviews();
