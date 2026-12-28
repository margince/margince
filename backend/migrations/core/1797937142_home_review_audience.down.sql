SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_day_version_fence_audience_member ON activity_audience_member;
DROP TRIGGER home_day_version_fence_audience_member_update ON activity_audience_member;
DROP FUNCTION queue_home_review_membership_loss();
CREATE TRIGGER home_day_version_fence_audience_member AFTER DELETE ON activity_audience_member
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
CREATE TRIGGER home_day_version_fence_audience_member_update AFTER UPDATE ON activity_audience_member
    REFERENCING OLD TABLE AS changed_rows FOR EACH STATEMENT EXECUTE FUNCTION home_access_on_changes();
