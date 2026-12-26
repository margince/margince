SET LOCAL lock_timeout = '3s';

CREATE TRIGGER home_day_version_lead_origin
    AFTER INSERT OR DELETE OR UPDATE OF key, label, label_key ON lead_origin
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
