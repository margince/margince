SET LOCAL lock_timeout = '3s';

ALTER TABLE home_day_version_everyone ADD COLUMN scrub_version bigint NOT NULL DEFAULT 0;
ALTER TABLE home_advice_revision ADD COLUMN access_stamp bytea;

-- An earlier answer has no access stamp, and its grant may have ended since. No reader may see it.
UPDATE home_advice_revision SET evidence='[]',payload='{}',facts_key='',withdrawn_at=statement_timestamp()
 WHERE withdrawn_at IS NULL;

-- An erasure hides every shared review. Saved advice is scrubbed by record, so its
-- stamp leaves these raises out and an unrelated answer stays readable.
CREATE FUNCTION bump_home_scrub_version() RETURNS void LANGUAGE sql AS $$
    INSERT INTO home_day_version_everyone (backend, access_version, scrub_version) VALUES (pg_backend_pid(), 1, 1)
    ON CONFLICT (backend) DO UPDATE SET version = home_day_version_everyone.version + 1,
        access_version = home_day_version_everyone.access_version + 1,
        scrub_version = home_day_version_everyone.scrub_version + 1, bumped_at = now()
$$;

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
                PERFORM bump_home_scrub_version();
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

-- Advice follows an automatic renewal to the new passport, so ending that one still clears it.
CREATE OR REPLACE FUNCTION forget_advice_on_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    renewed uuid;
BEGIN
    SELECT p.id INTO renewed FROM agent_standing_grant g JOIN passport p ON p.id=g.passport_id
     WHERE g.user_id=OLD.on_behalf_of AND g.agent_spec='home_review' AND g.state='granted'
       AND g.defaulted AND p.revoked_at IS NULL AND p.expires_at>clock_timestamp();
    IF renewed IS NULL THEN
        UPDATE home_advice_revision SET evidence='[]',payload='{}',facts_key='',withdrawn_at=statement_timestamp()
         WHERE reader_id=OLD.on_behalf_of AND passport_id=OLD.id AND withdrawn_at IS NULL;
    ELSE
        UPDATE home_advice_revision SET passport_id=renewed
         WHERE reader_id=OLD.on_behalf_of AND passport_id=OLD.id AND withdrawn_at IS NULL;
    END IF;
    RETURN NULL;
END$$;

-- Prose can name a contact or lead it does not cite, so their erasure clears every answer.
-- Other records clear what cites them, with the tasks and transcripts derived from a message.
CREATE OR REPLACE FUNCTION forget_advice_sources() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.entity_type IN ('contact','lead') THEN
        -- A publisher either finishes before this clear or sees the new access version.
        LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE;
        UPDATE home_advice_revision SET evidence='[]',payload='{}',facts_key='',withdrawn_at=statement_timestamp()
         WHERE withdrawn_at IS NULL;
        RETURN NULL;
    END IF;
    WITH RECURSIVE affected(kind,id) AS (
        SELECT NEW.entity_type::text, NEW.entity_id
        UNION
        SELECT 'activity'::text,a.id FROM activity a JOIN affected p
          ON p.kind='activity' AND a.source_activity_id=p.id
    )
    UPDATE home_advice_revision AS r
       SET evidence='[]',payload='{}',facts_key='',withdrawn_at=statement_timestamp()
      FROM affected
     WHERE r.withdrawn_at IS NULL AND r.evidence @>
           jsonb_build_array(jsonb_build_object('kind',affected.kind,'id',affected.id));
    RETURN NULL;
END$$;
