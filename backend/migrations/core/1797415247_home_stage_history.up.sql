SET LOCAL lock_timeout = '3s';

-- A history correction can invalidate a milestone without moving the deal.
CREATE OR REPLACE FUNCTION home_day_version_stage_history() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(home_day_version_owners_of_deal(COALESCE(NEW.deal_id, OLD.deal_id)));
    IF TG_OP = 'UPDATE' AND OLD.deal_id IS DISTINCT FROM NEW.deal_id THEN
        PERFORM bump_home_day_version(home_day_version_owners_of_deal(OLD.deal_id));
    END IF;
    RETURN NULL;
END $$;

DROP TRIGGER IF EXISTS home_day_version_stage_history ON deal_stage_history;
CREATE TRIGGER home_day_version_stage_history AFTER INSERT OR UPDATE OR DELETE ON deal_stage_history
    FOR EACH ROW EXECUTE FUNCTION home_day_version_stage_history();
