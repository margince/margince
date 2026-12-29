SET LOCAL lock_timeout = '3s';

CREATE TRIGGER home_day_version_offer AFTER INSERT OR UPDATE OR DELETE ON offer
    FOR EACH ROW EXECUTE FUNCTION home_day_version_stage_history();

CREATE FUNCTION home_day_version_offer_line() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE affected uuid;
BEGIN
    FOR affected IN
        SELECT DISTINCT deal_id FROM offer WHERE id IN (OLD.offer_id, NEW.offer_id) ORDER BY deal_id
    LOOP
        PERFORM bump_home_day_version(home_day_version_owners_of_deal(affected));
    END LOOP;
    RETURN NULL;
END $$;

CREATE TRIGGER home_day_version_offer_line AFTER INSERT OR UPDATE OR DELETE ON offer_line_item
    FOR EACH ROW EXECUTE FUNCTION home_day_version_offer_line();
