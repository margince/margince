SET LOCAL lock_timeout = '3s';

-- Only email and note sources, including their derived tasks, are tracked
-- by every publication that can pass home_review_depends_on.
CREATE FUNCTION queue_home_review_sources(sources uuid[]) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF cardinality(sources) = 0 THEN
        RETURN;
    END IF;
    IF EXISTS (
        SELECT FROM unnest(sources) AS s(id) LEFT JOIN activity a USING (id)
        WHERE a.id IS NULL OR a.kind NOT IN ('email','note')
    ) THEN
        PERFORM bump_home_access_version();
    ELSE
        INSERT INTO home_review_pending_mail(message_id)
        SELECT DISTINCT id FROM unnest(sources) AS s(id) ON CONFLICT DO NOTHING;
    END IF;
END$$;

CREATE OR REPLACE FUNCTION queue_home_review_membership_loss() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM queue_home_review_sources(ARRAY(SELECT DISTINCT activity_id FROM changed_rows));
    RETURN NULL;
END$$;

-- Changing a link can remove reach on either end. The deferred check
-- sees the whole transaction, including a review published during the write.
CREATE FUNCTION queue_home_review_relation_loss() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.activity_id IS DISTINCT FROM NEW.activity_id THEN
        PERFORM queue_home_review_sources(ARRAY[OLD.activity_id, NEW.activity_id]);
    ELSE
        PERFORM queue_home_review_sources(ARRAY[OLD.activity_id]);
    END IF;
    RETURN NULL;
END$$;

CREATE FUNCTION home_review_activity_reach() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF OLD.kind IN ('email','note') AND NEW.kind = OLD.kind AND NEW.id = OLD.id THEN
        INSERT INTO home_review_pending_mail(message_id) VALUES (OLD.id) ON CONFLICT DO NOTHING;
    ELSE
        PERFORM bump_home_access_version();
    END IF;
    RETURN NULL;
END$$;

CREATE OR REPLACE FUNCTION home_day_version_on_first_link() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM queue_home_review_sources(ARRAY(
        SELECT n.activity_id
          FROM (SELECT activity_id, count(*) AS added FROM added_links GROUP BY activity_id) n
          JOIN activity a ON a.id = n.activity_id AND a.created_at < now()
         WHERE n.added = (SELECT count(*) FROM activity_link l WHERE l.activity_id = n.activity_id)
    ));
    RETURN NULL;
END $$;

CREATE OR REPLACE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity
    FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience
    AND NOT (old.kind IN ('email','note') AND new.kind = old.kind
        AND old.audience IN ('workspace','participants') AND new.audience IN ('workspace','participants')))
    OR (old.internal_mail_authorization IS NULL AND new.internal_mail_authorization IS NOT NULL)
    OR (old.assignee_id IS DISTINCT FROM new.assignee_id)
    OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague))
    OR (old.captured_by IS DISTINCT FROM new.captured_by)
    OR (old.source_system IS DISTINCT FROM new.source_system)
    OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id)))
    EXECUTE FUNCTION home_day_version_everyone();

-- Keep independent checks so an archive never masks an ownership or
-- authorization change made in the same statement.
CREATE TRIGGER home_review_activity_loss AFTER UPDATE ON activity
    FOR EACH ROW WHEN (
        ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL))
        OR ((old.hidden_at IS NULL) AND (new.hidden_at IS NOT NULL))
        OR (old.archived_at IS NULL AND new.archived_at IS NOT NULL
            AND (new.system_text #>> '{subject,code}' IS DISTINCT FROM 'core.erased'
                OR old.system_text #>> '{subject,code}' IS NOT DISTINCT FROM 'core.erased'
                OR new.body IS NOT NULL OR new.raw IS NOT NULL))
    )
    EXECUTE FUNCTION home_review_activity_reach();

CREATE OR REPLACE TRIGGER home_day_version_fence_link_removed AFTER DELETE ON activity_link
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT
    EXECUTE FUNCTION queue_home_review_membership_loss();

CREATE OR REPLACE TRIGGER home_day_version_fence_link_change AFTER UPDATE ON activity_link
    FOR EACH ROW WHEN (((old.activity_id IS DISTINCT FROM new.activity_id)
        OR (old.contact_id IS DISTINCT FROM new.contact_id)
        OR (old.company_id IS DISTINCT FROM new.company_id)
        OR (old.deal_id IS DISTINCT FROM new.deal_id)
        OR (old.lead_id IS DISTINCT FROM new.lead_id)
        OR (old.project_id IS DISTINCT FROM new.project_id)))
    EXECUTE FUNCTION queue_home_review_relation_loss();

CREATE OR REPLACE TRIGGER home_day_version_fence_participant AFTER UPDATE ON activity_participant
    FOR EACH ROW WHEN (((old.user_id IS NOT NULL) AND ((old.user_id IS DISTINCT FROM new.user_id)
        OR (old.activity_id IS DISTINCT FROM new.activity_id)
        OR ((old.address IS NOT NULL) AND (new.address IS NULL))
        OR ((old.contact_id IS NOT NULL) AND (new.contact_id IS NULL))
        OR ((old.channel_user_id IS NOT NULL) AND (new.channel_user_id IS NULL)))))
    EXECUTE FUNCTION queue_home_review_relation_loss();

CREATE OR REPLACE TRIGGER home_day_version_fence_participant_removed AFTER DELETE ON activity_participant
    FOR EACH ROW WHEN ((old.user_id IS NOT NULL))
    EXECUTE FUNCTION queue_home_review_relation_loss();
