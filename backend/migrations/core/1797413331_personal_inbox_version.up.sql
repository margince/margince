SET LOCAL lock_timeout = '3s';

-- A message filed on a contact alone has no deal owner to wake.
DROP TRIGGER IF EXISTS home_day_version_import ON capture_import;
CREATE TRIGGER home_day_version_import AFTER INSERT ON capture_import
    FOR EACH ROW WHEN (NEW.user_id IS NOT NULL) EXECUTE FUNCTION home_day_version_dismissal();

DROP TRIGGER IF EXISTS home_day_version_recipient ON activity_participant;
CREATE TRIGGER home_day_version_recipient AFTER INSERT ON activity_participant
    FOR EACH ROW WHEN (NEW.user_id IS NOT NULL) EXECUTE FUNCTION home_day_version_dismissal();

CREATE OR REPLACE FUNCTION home_day_version_reader_state() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(ARRAY[COALESCE(NEW.reader_id, OLD.reader_id)]);
    RETURN NULL;
END $$;

DROP TRIGGER IF EXISTS home_day_version_reader_state ON activity_reader_state;
CREATE TRIGGER home_day_version_reader_state AFTER INSERT OR UPDATE OR DELETE ON activity_reader_state
    FOR EACH ROW EXECUTE FUNCTION home_day_version_reader_state();
