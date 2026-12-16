SET LOCAL lock_timeout = '3s';

DROP TRIGGER IF EXISTS home_day_version_reader_state ON activity_reader_state;
DROP FUNCTION IF EXISTS home_day_version_reader_state();
DROP TRIGGER IF EXISTS home_day_version_recipient ON activity_participant;
DROP TRIGGER IF EXISTS home_day_version_import ON capture_import;
