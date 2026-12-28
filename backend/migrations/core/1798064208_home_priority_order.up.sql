SET LOCAL lock_timeout = '3s';

-- Order belongs to the reader. The shared prose stays under the publication's
-- stricter proof and can be forgotten without discarding independent choices.
CREATE TABLE home_priority_order (
    user_id uuid PRIMARY KEY REFERENCES app_user(id) ON DELETE CASCADE,
    grant_id uuid NOT NULL REFERENCES agent_standing_grant(id) ON DELETE CASCADE,
    revision uuid NOT NULL,
    reviewed_at timestamptz NOT NULL,
    choices jsonb NOT NULL CHECK (jsonb_typeof(choices) = 'array')
);
CREATE INDEX home_priority_order_grant ON home_priority_order(grant_id);
GRANT SELECT, INSERT, UPDATE, DELETE ON home_priority_order TO margince_app;

-- Older workers can still publish during an upgrade. Capture the same order
-- under their publication lock. A change to Access alone cannot restore it.
CREATE FUNCTION save_home_priority_order() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    ranked jsonb;
    publication home_review;
BEGIN
    publication := CASE WHEN TG_OP='DELETE' THEN OLD ELSE NEW END;
    -- Upgrade on the next confirmation or before an authority fence drops
    -- legacy prose. Never rebuild a scrubbed selection from the same revision.
    IF TG_OP <> 'INSERT' AND EXISTS (
        SELECT FROM home_priority_order WHERE user_id=publication.user_id
          AND (TG_OP='DELETE' OR (revision=publication.revision AND reviewed_at=publication.reviewed_at))
    ) THEN
        RETURN NULL;
    END IF;
    SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'refs',refs, 'version',publication.result->'work_versions'->key, 'evidence',item->'evidence'
    )) ORDER BY (key = publication.result->>'First') DESC, pos) INTO ranked
    FROM jsonb_array_elements(NULLIF(publication.result->'Decisions','null')) WITH ORDINALITY d(item,pos)
    CROSS JOIN LATERAL (SELECT item->>'id' AS key, publication.result->'continuity'->'Items'->(item->>'id') AS refs) choice
    WHERE item->>'action' IN ('act','check') AND refs->>0 = key
      AND (key NOT LIKE 'lead:%' OR publication.result->'lead_sources' = 'true');
    IF ranked IS NULL AND (publication.result->'Partial' = 'true' OR EXISTS (
        SELECT FROM jsonb_array_elements(NULLIF(publication.result->'Decisions','null')) d
         WHERE d->>'action' IN ('act','check')
    )) THEN
        RETURN NULL;
    END IF;
    INSERT INTO home_priority_order(user_id, grant_id, revision, reviewed_at, choices)
    SELECT publication.user_id,g.id,publication.revision,publication.reviewed_at,coalesce(ranked,'[]')
      FROM agent_standing_grant g JOIN passport p ON p.id=g.passport_id
     WHERE g.user_id=publication.user_id AND g.agent_spec='home_review'
       AND g.state='granted' AND g.passport_id=publication.passport_id AND (TG_OP='DELETE' OR p.revoked_at IS NULL)
    ON CONFLICT (user_id) DO UPDATE SET grant_id=excluded.grant_id,revision=excluded.revision,
        reviewed_at=excluded.reviewed_at, choices=excluded.choices;
    RETURN NULL;
END$$;
CREATE TRIGGER save_home_priority_order AFTER INSERT OR UPDATE OF cursor_hash OR DELETE ON home_review
    FOR EACH ROW EXECUTE FUNCTION save_home_priority_order();

CREATE FUNCTION withdraw_home_priority_order() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME='passport' THEN
        DELETE FROM home_priority_order o USING agent_standing_grant g
         WHERE o.grant_id=g.id AND g.passport_id=OLD.id;
    ELSE
        DELETE FROM home_priority_order WHERE grant_id=OLD.id;
    END IF;
    RETURN NULL;
END$$;
-- A credential replacement revokes the old passport before linking its
-- successor. Only a revocation still bound at commit ends the order.
CREATE CONSTRAINT TRIGGER revoke_home_priority_order AFTER UPDATE OF revoked_at ON passport
    DEFERRABLE INITIALLY DEFERRED FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
    EXECUTE FUNCTION withdraw_home_priority_order();
CREATE TRIGGER withdraw_home_priority_order AFTER UPDATE ON agent_standing_grant
    FOR EACH ROW WHEN (OLD.agent_spec='home_review' AND
        (NEW.state <> 'granted' OR NEW.agent_spec <> OLD.agent_spec OR NEW.user_id <> OLD.user_id))
    EXECUTE FUNCTION withdraw_home_priority_order();

-- Runs after forget_home_on_scrub under its publication lock. Remove the
-- entire reference chain, including a task made from a purged message.
CREATE FUNCTION scrub_home_priority_order() RETURNS trigger LANGUAGE plpgsql AS $$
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
CREATE TRIGGER scrub_home_priority_order AFTER INSERT ON audit_log
    FOR EACH ROW WHEN (NEW.action IN ('erase','anonymize','restrict'))
    EXECUTE FUNCTION scrub_home_priority_order();
