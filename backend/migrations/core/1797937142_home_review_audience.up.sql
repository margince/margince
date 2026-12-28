SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_day_version_fence_audience_member ON activity_audience_member;
DROP TRIGGER home_day_version_fence_audience_member_update ON activity_audience_member;

CREATE FUNCTION queue_home_review_membership_loss() RETURNS trigger LANGUAGE plpgsql AS $$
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

CREATE TRIGGER home_day_version_fence_audience_member AFTER DELETE ON activity_audience_member
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION queue_home_review_membership_loss();
CREATE TRIGGER home_day_version_fence_audience_member_update AFTER UPDATE ON activity_audience_member
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION queue_home_review_membership_loss();
