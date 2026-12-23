SET LOCAL lock_timeout = '3s';

DROP TRIGGER home_day_version_lead_signal_update ON lead_manual_signal;
DROP FUNCTION home_day_version_lead_signal_update();
DROP TRIGGER home_day_version_lead_signal_delete ON lead_manual_signal;
DROP TRIGGER home_day_version_lead_signal_insert ON lead_manual_signal;
DROP TRIGGER home_day_version_lead_score_delete ON lead_score_history;
DROP TRIGGER home_day_version_lead_score_evidence ON lead_score_history;
DROP FUNCTION home_day_version_lead_score_evidence();
DROP TRIGGER home_day_version_lead_insert ON lead;
DROP TRIGGER home_day_version_lead_delete ON lead;
DROP TRIGGER home_day_version_lead ON lead;
DROP FUNCTION bump_home_lead_owners(uuid[]);

CREATE OR REPLACE FUNCTION home_day_version_lead() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF (TG_OP <> 'DELETE' AND NEW.owner_id IS NULL) OR (TG_OP <> 'INSERT' AND OLD.owner_id IS NULL) THEN
        PERFORM bump_home_day_version(home_day_version_sdr_seats()
            || ARRAY[CASE WHEN TG_OP <> 'DELETE' THEN NEW.owner_id END, CASE WHEN TG_OP <> 'INSERT' THEN OLD.owner_id END]);
        RETURN NULL;
    END IF;
    IF TG_OP = 'INSERT' THEN
        PERFORM bump_home_day_version(ARRAY[NEW.owner_id]);
    ELSIF TG_OP = 'DELETE' THEN
        PERFORM bump_home_day_version(ARRAY[OLD.owner_id]);
    ELSE
        PERFORM bump_home_day_version(ARRAY[NEW.owner_id, OLD.owner_id]);
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER home_day_version_lead AFTER INSERT OR UPDATE OR DELETE ON lead
    FOR EACH ROW EXECUTE FUNCTION home_day_version_lead();

CREATE OR REPLACE FUNCTION bump_home_day_version(sellers uuid[]) RETURNS void LANGUAGE sql AS $$
    INSERT INTO home_day_version (seller_id, backend)
    SELECT DISTINCT s, pg_backend_pid() FROM unnest(sellers) AS s WHERE s IS NOT NULL
    ON CONFLICT (seller_id, backend) DO UPDATE SET version = home_day_version.version + 1, bumped_at = now()
$$;

ALTER TABLE home_day_version DROP COLUMN last_writer;
