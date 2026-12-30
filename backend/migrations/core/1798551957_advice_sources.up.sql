SET LOCAL lock_timeout = '3s';

CREATE SEQUENCE home_advice_generation;
GRANT USAGE ON SEQUENCE home_advice_generation TO margince_app;

-- A renewed grant can replace its passport in the same transaction.
CREATE FUNCTION forget_advice_on_revocation() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (
        SELECT FROM agent_standing_grant g JOIN passport p ON p.id=g.passport_id
        WHERE g.user_id=OLD.on_behalf_of AND g.agent_spec='home_review' AND g.state='granted'
          AND g.defaulted AND p.revoked_at IS NULL AND p.expires_at>clock_timestamp()
    ) THEN
        UPDATE home_advice_revision SET evidence='[]',payload='{}',facts_key='',withdrawn_at=statement_timestamp()
        WHERE reader_id=OLD.on_behalf_of AND passport_id=OLD.id AND withdrawn_at IS NULL;
    END IF;
    RETURN NULL;
END$$;

CREATE CONSTRAINT TRIGGER forget_advice_on_revocation AFTER UPDATE ON passport
DEFERRABLE INITIALLY DEFERRED FOR EACH ROW
WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL)
EXECUTE FUNCTION forget_advice_on_revocation();

-- Include tasks and transcripts derived from the erased message.
CREATE FUNCTION forget_advice_sources() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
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

CREATE TRIGGER forget_advice_sources AFTER INSERT ON audit_log
FOR EACH ROW WHEN (NEW.entity_type IN ('activity','lead','deal','contact','company','offer','attachment')
                   AND home_scrub_required(NEW.action,NEW.entity_type,NEW.actor_type,NEW.evidence))
EXECUTE FUNCTION forget_advice_sources();
