SET LOCAL lock_timeout = '3s';
DROP TRIGGER scrub_home_priority_order ON audit_log;
DROP FUNCTION scrub_home_priority_order();
DROP TRIGGER withdraw_home_priority_order ON agent_standing_grant;
DROP TRIGGER revoke_home_priority_order ON passport;
DROP FUNCTION withdraw_home_priority_order();
DROP TRIGGER save_home_priority_order ON home_review;
DROP FUNCTION save_home_priority_order();
DROP TABLE home_priority_order;
