SET LOCAL lock_timeout = '3s';
DROP TRIGGER IF EXISTS home_day_version_stage_history ON deal_stage_history;
DROP FUNCTION IF EXISTS home_day_version_stage_history();
