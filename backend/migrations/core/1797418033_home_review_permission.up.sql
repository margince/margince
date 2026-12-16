SET LOCAL lock_timeout = '3s';

-- Even a first refusal changes which advice this seller sees.
DROP TRIGGER IF EXISTS home_day_version_review_answer ON agent_standing_grant;
CREATE TRIGGER home_day_version_review_answer AFTER INSERT ON agent_standing_grant
    FOR EACH ROW WHEN (NEW.agent_spec = 'home_review')
    EXECUTE FUNCTION home_day_version_dismissal();

DROP TRIGGER IF EXISTS home_day_version_review_change ON agent_standing_grant;
CREATE TRIGGER home_day_version_review_change AFTER UPDATE OF state, passport_id ON agent_standing_grant
    FOR EACH ROW WHEN (NEW.agent_spec = 'home_review' AND
        (NEW.state IS DISTINCT FROM OLD.state OR NEW.passport_id IS DISTINCT FROM OLD.passport_id))
    EXECUTE FUNCTION home_day_version_dismissal();

DROP TRIGGER IF EXISTS home_day_version_review_removed ON agent_standing_grant;
CREATE TRIGGER home_day_version_review_removed AFTER DELETE ON agent_standing_grant
    FOR EACH ROW WHEN (OLD.agent_spec = 'home_review')
    EXECUTE FUNCTION home_day_version_dismissal();
