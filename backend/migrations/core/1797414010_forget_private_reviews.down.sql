SET LOCAL lock_timeout = '3s';

DROP TRIGGER IF EXISTS forget_home_on_scrub ON audit_log;
DROP TRIGGER IF EXISTS forget_home_on_authority ON report_projection_fence;
DROP TRIGGER IF EXISTS forget_home_on_revocation ON passport;
DROP TRIGGER IF EXISTS forget_home_on_withdrawal ON agent_standing_grant;
DROP FUNCTION IF EXISTS forget_home_reviews();
