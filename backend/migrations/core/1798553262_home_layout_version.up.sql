SET LOCAL lock_timeout = '3s';

CREATE TRIGGER home_day_version_layout AFTER INSERT OR UPDATE OR DELETE ON home_layout
    FOR EACH ROW EXECUTE FUNCTION home_day_version_dismissal();
