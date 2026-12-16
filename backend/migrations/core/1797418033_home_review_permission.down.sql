SET LOCAL lock_timeout = '3s';
DROP TRIGGER IF EXISTS home_day_version_review_removed ON agent_standing_grant;
DROP TRIGGER IF EXISTS home_day_version_review_change ON agent_standing_grant;
DROP TRIGGER IF EXISTS home_day_version_review_answer ON agent_standing_grant;
