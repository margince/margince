SET LOCAL lock_timeout = '3s';

-- A rescore writes individual leads and their evidence in one transaction.
-- The tag needs to change only once before the new state becomes visible.
ALTER TABLE home_day_version ADD COLUMN last_writer xid8;

CREATE OR REPLACE FUNCTION bump_home_day_version(sellers uuid[]) RETURNS void LANGUAGE sql AS $$
    INSERT INTO home_day_version (seller_id, backend, last_writer)
    SELECT DISTINCT s, pg_backend_pid(), pg_current_xact_id() FROM unnest(sellers) AS s WHERE s IS NOT NULL
    ON CONFLICT (seller_id, backend) DO UPDATE SET version = home_day_version.version + 1, bumped_at = now(), last_writer = EXCLUDED.last_writer
$$;

CREATE FUNCTION bump_home_lead_owners(owners uuid[]) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF array_position(owners, NULL) IS NOT NULL THEN
        owners := owners || home_day_version_sdr_seats();
    END IF;
    PERFORM bump_home_day_version(ARRAY(
        SELECT DISTINCT seat FROM unnest(owners) seat
        WHERE seat IS NOT NULL AND NOT EXISTS (
            SELECT 1 FROM home_day_version v WHERE v.seller_id = seat
            AND v.backend = pg_backend_pid() AND v.last_writer = pg_current_xact_id()
        )
    ));
END $$;

DROP TRIGGER home_day_version_lead ON lead;

CREATE OR REPLACE FUNCTION home_day_version_lead() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        PERFORM bump_home_lead_owners(ARRAY(
            SELECT DISTINCT unnest(ARRAY[o.owner_id, n.owner_id])
            FROM prior_leads o FULL JOIN changed_leads n USING (id)
            WHERE ROW(o.id, o.full_name, o.company_name, o.title,
            o.email, o.phone, o.owner_id, o.status, o.score,
            o.score_override_reason, o.source, o.origin, o.created_at, o.routed_at,
            o.first_response_at, o.archived_at, o.merged_into_id, o.colleague_test_at, o.status_set_by,
            o.partner_company_id, o.from_contact_id, o.qualified_deal_id, o.source_system)
            IS DISTINCT FROM ROW(n.id, n.full_name, n.company_name, n.title,
            n.email, n.phone, n.owner_id, n.status, n.score,
            n.score_override_reason, n.source, n.origin, n.created_at, n.routed_at,
            n.first_response_at, n.archived_at, n.merged_into_id, n.colleague_test_at, n.status_set_by,
            n.partner_company_id, n.from_contact_id, n.qualified_deal_id, n.source_system)
            -- An unassigned inquiry is claimed with its edit version. A
            -- lead without linked mail or a form cannot enter that pool.
            OR (n.owner_id IS NULL AND o.version IS DISTINCT FROM n.version
                AND n.archived_at IS NULL AND n.merged_into_id IS NULL AND n.colleague_test_at IS NULL
                AND n.first_response_at IS NULL AND n.status IN ('new','contacted','engaged')
                AND EXISTS (SELECT 1 FROM activity_link link WHERE link.lead_id = n.id))
        ));
    ELSIF TG_OP = 'INSERT' THEN
        PERFORM bump_home_lead_owners(ARRAY(SELECT DISTINCT owner_id FROM changed_leads));
    ELSE
        PERFORM bump_home_lead_owners(ARRAY(SELECT DISTINCT owner_id FROM prior_leads));
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER home_day_version_lead AFTER UPDATE ON lead
    REFERENCING OLD TABLE AS prior_leads NEW TABLE AS changed_leads
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead();
CREATE TRIGGER home_day_version_lead_insert AFTER INSERT ON lead
    REFERENCING NEW TABLE AS changed_leads
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead();
CREATE TRIGGER home_day_version_lead_delete AFTER DELETE ON lead
    REFERENCING OLD TABLE AS prior_leads
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead();

-- Different evidence can explain the same score. The lead itself need not move.
CREATE FUNCTION home_day_version_lead_score_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_lead_owners(ARRAY(
        SELECT DISTINCT l.owner_id FROM evidence_rows s JOIN lead l ON l.id = s.lead_id
    ));
    RETURN NULL;
END $$;
CREATE TRIGGER home_day_version_lead_score_evidence AFTER INSERT ON lead_score_history
    REFERENCING NEW TABLE AS evidence_rows
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead_score_evidence();

CREATE TRIGGER home_day_version_lead_score_delete AFTER DELETE ON lead_score_history
    REFERENCING OLD TABLE AS evidence_rows
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead_score_evidence();

-- An active manual signal keeps an import out of the dormant group even
-- when rounding leaves its score unchanged.
CREATE TRIGGER home_day_version_lead_signal_insert AFTER INSERT ON lead_manual_signal
    REFERENCING NEW TABLE AS evidence_rows
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead_score_evidence();
CREATE TRIGGER home_day_version_lead_signal_delete AFTER DELETE ON lead_manual_signal
    REFERENCING OLD TABLE AS evidence_rows
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead_score_evidence();

CREATE FUNCTION home_day_version_lead_signal_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_lead_owners(ARRAY(
        SELECT DISTINCT l.owner_id
        FROM prior_signals o FULL JOIN changed_signals n USING (id)
        JOIN lead l ON l.id IN (o.lead_id, n.lead_id)
        WHERE o.lead_id IS DISTINCT FROM n.lead_id
           OR (o.superseded_at IS NULL) <> (n.superseded_at IS NULL)
    ));
    RETURN NULL;
END $$;

CREATE TRIGGER home_day_version_lead_signal_update AFTER UPDATE ON lead_manual_signal
    REFERENCING OLD TABLE AS prior_signals NEW TABLE AS changed_signals
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_lead_signal_update();
