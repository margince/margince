-- The latest mail on Home can change without an edit to the activity.
-- A successful resend also changes what Home reports for the original send.
CREATE FUNCTION home_day_version_delivery() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    sellers uuid[] := '{}';
    originals uuid[] := '{}';
    original_activity uuid;
BEGIN
    IF TG_OP <> 'DELETE' THEN
        sellers := sellers || home_day_version_filed_on(NEW.activity_id);
        originals := originals || ARRAY[NEW.resent_from];
    END IF;
    IF TG_OP <> 'INSERT' THEN
        sellers := sellers || home_day_version_filed_on(OLD.activity_id);
        originals := originals || ARRAY[OLD.resent_from];
    END IF;
    FOR original_activity IN SELECT activity_id FROM comms_outbound WHERE id = ANY(originals) LOOP
        sellers := sellers || home_day_version_filed_on(original_activity);
    END LOOP;
    PERFORM bump_home_day_version(sellers);
    RETURN NULL;
END $$;

CREATE TRIGGER home_day_version_delivery
    AFTER INSERT OR DELETE OR UPDATE OF activity_id, resent_from, status, sent_at,
        inflight_at, reason, sent_by_hand_activity_id, provider_message_id, bounced_at, bounce_kind, bounce_recipient, recipients, cc, bcc
    ON comms_outbound FOR EACH ROW EXECUTE FUNCTION home_day_version_delivery();
