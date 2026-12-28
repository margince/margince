SET LOCAL lock_timeout = '3s';

CREATE OR REPLACE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity
    FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience
    AND NOT (old.kind IN ('email','note') AND new.kind = old.kind
        AND old.audience IN ('workspace','participants') AND new.audience IN ('workspace','participants')))
    OR (old.internal_mail_authorization IS NULL AND new.internal_mail_authorization IS NOT NULL)
    OR ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL))
        OR ((old.hidden_at IS NULL) AND (new.hidden_at IS NOT NULL))
        OR (old.archived_at IS NULL AND new.archived_at IS NOT NULL
            AND (new.system_text #>> '{subject,code}' IS DISTINCT FROM 'core.erased'
                OR old.system_text #>> '{subject,code}' IS NOT DISTINCT FROM 'core.erased'
                OR new.body IS NOT NULL OR new.raw IS NOT NULL))
    OR (old.assignee_id IS DISTINCT FROM new.assignee_id)
    OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague))
    OR (old.captured_by IS DISTINCT FROM new.captured_by)
    OR (old.source_system IS DISTINCT FROM new.source_system)
    OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id)))
    EXECUTE FUNCTION home_day_version_everyone();

CREATE OR REPLACE TRIGGER home_day_version_fence_link_removed AFTER DELETE ON activity_link
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();

CREATE OR REPLACE TRIGGER home_day_version_fence_link_change AFTER UPDATE ON activity_link
    FOR EACH ROW WHEN (((old.activity_id IS DISTINCT FROM new.activity_id)
        OR (old.contact_id IS DISTINCT FROM new.contact_id)
        OR (old.company_id IS DISTINCT FROM new.company_id)
        OR (old.deal_id IS DISTINCT FROM new.deal_id)
        OR (old.lead_id IS DISTINCT FROM new.lead_id)
        OR (old.project_id IS DISTINCT FROM new.project_id)))
    EXECUTE FUNCTION home_day_version_everyone();

CREATE OR REPLACE TRIGGER home_day_version_fence_participant AFTER UPDATE ON activity_participant
    FOR EACH ROW WHEN (((old.user_id IS NOT NULL) AND ((old.user_id IS DISTINCT FROM new.user_id)
        OR (old.activity_id IS DISTINCT FROM new.activity_id)
        OR ((old.address IS NOT NULL) AND (new.address IS NULL))
        OR ((old.contact_id IS NOT NULL) AND (new.contact_id IS NULL))
        OR ((old.channel_user_id IS NOT NULL) AND (new.channel_user_id IS NULL)))))
    EXECUTE FUNCTION home_day_version_everyone();

CREATE OR REPLACE TRIGGER home_day_version_fence_participant_removed AFTER DELETE ON activity_participant
    FOR EACH ROW WHEN ((old.user_id IS NOT NULL)) EXECUTE FUNCTION home_day_version_everyone();

CREATE OR REPLACE FUNCTION home_day_version_on_first_link() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM (SELECT DISTINCT activity_id FROM added_links) n
          JOIN activity a ON a.id = n.activity_id AND a.created_at < now()
         WHERE (SELECT count(*) FROM activity_link l WHERE l.activity_id = n.activity_id)
             = (SELECT count(*) FROM added_links al WHERE al.activity_id = n.activity_id)
    ) THEN
        PERFORM bump_home_access_version();
    END IF;
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION queue_home_review_membership_loss() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    -- Only the old membership can lose access. Missing rows and other kinds
    -- have no mail or note source guarantee.
    IF EXISTS (
        SELECT FROM changed_rows c LEFT JOIN activity a ON a.id = c.activity_id
        WHERE a.id IS NULL OR a.kind NOT IN ('email','note')
    ) THEN
        PERFORM bump_home_access_version();
    ELSE
        INSERT INTO home_review_pending_mail(message_id)
        SELECT DISTINCT activity_id FROM changed_rows ON CONFLICT DO NOTHING;
    END IF;
    RETURN NULL;
END$$;

DROP TRIGGER home_review_activity_loss ON activity;
DROP FUNCTION home_review_activity_reach();
DROP FUNCTION queue_home_review_relation_loss();
DROP FUNCTION queue_home_review_sources(uuid[]);
