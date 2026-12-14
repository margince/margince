-- The day version of a seller's Home: one counter per seller, raised in the
-- same transaction as every write that can change what that seller's Home
-- shows. GET /v1/home/deals answers it as its ETag, so a check reads the
-- counters and answers 304 while the number is unchanged.
--
-- One mechanism: triggers on the tables Home reads. Every trigger calls
-- bump_home_day_version, so no module writes this table and no module has to
-- remember to. The triggers fire inside the writing transaction.
--
-- Whose counter moves:
--   deal                      the deal owner and the owner of the deal's account, old and new
--   activity                  the assignee, and the owners of the deals and leads it is filed on
--   activity_link             the same, when an activity is filed on or taken off a deal or lead
--   lead                      the lead owner; with no owner, every seller
--   company                   the account owner, old and new, and the owners of its deals
--   deal_advice               the seller the sentence was written for
--   lead with no owner        the seats of every live team, which are who Home offers it to
--   deal_move_dismissal       the seller who dismissed
--   app_user                  the seller whose language, zone or working hours changed;
--                             every seller when a display name changed
--   contact, contact_email, contact_phone
--                             the owners of the deals and leads the contact is filed on
--   team, team_membership, role, role_assignment, record_grant, field_mask, contact_consent
--                             every seller: who may read what changed, and the
--                             rows one seller loses are not named by the write
--   stage, fx_rate, setting   every seller (setting only for installation.* keys)
--
-- A grant that expires writes nothing. The tag therefore also carries the
-- reader's next grant expiry (see HomeVersion).
SET LOCAL lock_timeout = '3s';

-- One counter row per seller AND per database backend. A writer raises only
-- the row of its own backend (pg_backend_pid()), and one backend runs one
-- transaction at a time, so two transactions never write the same row. They
-- cannot wait on each other or deadlock, whatever order they raise sellers in.
-- The reader sums a seller's rows. Only committed rows are visible, so a held
-- tag stops matching once the writer commits.
CREATE TABLE IF NOT EXISTS home_day_version (
    seller_id uuid NOT NULL,
    backend integer NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    bumped_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT home_day_version_pkey PRIMARY KEY (seller_id, backend),
    CONSTRAINT home_day_version_seller_id_fkey FOREIGN KEY (seller_id) REFERENCES app_user(id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT home_day_version_positive CHECK (version BETWEEN 1 AND 9007199254740991)
);

-- The same, for a change that reaches every seller: one row per backend, so
-- such a write touches one row of its own and no seller's row.
CREATE TABLE IF NOT EXISTS home_day_version_everyone (
    backend integer NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    bumped_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT home_day_version_everyone_pkey PRIMARY KEY (backend),
    CONSTRAINT home_day_version_everyone_positive CHECK (version BETWEEN 1 AND 9007199254740991)
);

COMMENT ON TABLE home_day_version IS 'Counters of a seller''s Home, one row per seller and database backend, raised by triggers in the transaction of every write that can change the seller''s Home. The version is the sum of the seller''s rows; a seller with no row has version 0.';
COMMENT ON TABLE home_day_version_everyone IS 'Counters of a change that reaches every seller''s Home, one row per database backend. Every seller''s version adds the sum of these rows.';

GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE home_day_version TO margince_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE home_day_version_everyone TO margince_app;

CREATE OR REPLACE FUNCTION bump_home_day_version(sellers uuid[]) RETURNS void LANGUAGE sql AS $$
    INSERT INTO home_day_version (seller_id, backend)
    SELECT DISTINCT s, pg_backend_pid() FROM unnest(sellers) AS s WHERE s IS NOT NULL
    ON CONFLICT (seller_id, backend) DO UPDATE SET version = home_day_version.version + 1, bumped_at = now()
$$;

CREATE OR REPLACE FUNCTION bump_home_day_version_all() RETURNS void LANGUAGE sql AS $$
    INSERT INTO home_day_version_everyone (backend) VALUES (pg_backend_pid())
    ON CONFLICT (backend) DO UPDATE SET version = home_day_version_everyone.version + 1, bumped_at = now()
$$;

CREATE OR REPLACE FUNCTION home_day_version_owners_of_deal(deal uuid) RETURNS uuid[] LANGUAGE sql STABLE AS $$
    SELECT COALESCE(array_agg(o), '{}') FROM (
        SELECT d.owner_id AS o FROM deal d WHERE d.id = deal
        UNION SELECT c.owner_id FROM deal d JOIN company c ON c.id = d.company_id WHERE d.id = deal
    ) s
$$;

CREATE OR REPLACE FUNCTION home_day_version_deal() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE sellers uuid[] := '{}';
BEGIN
    IF TG_OP <> 'DELETE' THEN
        sellers := sellers || home_day_version_owners_of_deal(NEW.id);
    END IF;
    IF TG_OP <> 'INSERT' THEN
        sellers := sellers || ARRAY[OLD.owner_id] || ARRAY(SELECT c.owner_id FROM company c WHERE c.id = OLD.company_id);
    END IF;
    PERFORM bump_home_day_version(sellers);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_filed_on(act uuid) RETURNS uuid[] LANGUAGE sql STABLE AS $$
    SELECT COALESCE(array_agg(o), '{}') FROM (
        SELECT d.owner_id AS o FROM activity_link l JOIN deal d ON d.id = l.deal_id WHERE l.activity_id = act
        UNION SELECT c.owner_id FROM activity_link l JOIN deal d ON d.id = l.deal_id JOIN company c ON c.id = d.company_id WHERE l.activity_id = act
        UNION SELECT e.owner_id FROM activity_link l JOIN lead e ON e.id = l.lead_id WHERE l.activity_id = act
    ) s
$$;

CREATE OR REPLACE FUNCTION home_day_version_activity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE sellers uuid[] := '{}';
BEGIN
    IF TG_OP <> 'DELETE' THEN
        sellers := sellers || ARRAY[NEW.assignee_id] || home_day_version_filed_on(NEW.id);
    END IF;
    IF TG_OP <> 'INSERT' THEN
        sellers := sellers || ARRAY[OLD.assignee_id] || home_day_version_filed_on(OLD.id);
    END IF;
    PERFORM bump_home_day_version(sellers);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_link() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    sellers uuid[] := '{}';
    unowned boolean := false;
BEGIN
    IF TG_OP <> 'DELETE' THEN
        sellers := sellers || home_day_version_owners_of_deal(NEW.deal_id)
            || ARRAY(SELECT e.owner_id FROM lead e WHERE e.id = NEW.lead_id)
            || ARRAY(SELECT a.assignee_id FROM activity a WHERE a.id = NEW.activity_id);
        unowned := unowned OR EXISTS (SELECT 1 FROM lead e WHERE e.id = NEW.lead_id AND e.owner_id IS NULL);
    END IF;
    IF TG_OP <> 'INSERT' THEN
        sellers := sellers || home_day_version_owners_of_deal(OLD.deal_id)
            || ARRAY(SELECT e.owner_id FROM lead e WHERE e.id = OLD.lead_id)
            || ARRAY(SELECT a.assignee_id FROM activity a WHERE a.id = OLD.activity_id);
        unowned := unowned OR EXISTS (SELECT 1 FROM lead e WHERE e.id = OLD.lead_id AND e.owner_id IS NULL);
    END IF;
    IF unowned THEN
        sellers := sellers || home_day_version_sdr_seats();
    END IF;
    PERFORM bump_home_day_version(sellers);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_sdr_seats() RETURNS uuid[] LANGUAGE sql STABLE AS $$
    SELECT COALESCE(array_agg(DISTINCT tm.user_id), '{}')
      FROM team_membership tm
      JOIN team t ON t.id = tm.team_id AND t.archived_at IS NULL
      JOIN app_user u ON u.id = tm.user_id AND NOT u.is_agent
$$;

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

CREATE OR REPLACE FUNCTION home_day_version_company() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(ARRAY[NEW.owner_id, OLD.owner_id]
        || ARRAY(SELECT d.owner_id FROM deal d WHERE d.company_id = NEW.id AND d.status = 'open'));
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_advice() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(ARRAY[COALESCE(NEW.owner_id, OLD.owner_id)]);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_everyone() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version_all();
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_owners_of_contact(contact uuid) RETURNS uuid[] LANGUAGE sql STABLE AS $$
    SELECT COALESCE(array_agg(DISTINCT o), '{}') FROM (
        SELECT d.owner_id AS o FROM activity_link c
          JOIN activity_link dl ON dl.activity_id = c.activity_id
          JOIN deal d ON d.id = dl.deal_id WHERE c.contact_id = contact
        UNION SELECT k.owner_id FROM activity_link c
          JOIN activity_link dl ON dl.activity_id = c.activity_id
          JOIN deal d ON d.id = dl.deal_id JOIN company k ON k.id = d.company_id WHERE c.contact_id = contact
        UNION SELECT e.owner_id FROM lead e WHERE e.from_contact_id = contact OR e.promoted_contact_id = contact
        UNION SELECT o.owner_id FROM contact o WHERE o.id = contact
    ) s
$$;

CREATE OR REPLACE FUNCTION home_day_version_contact() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(home_day_version_owners_of_contact(COALESCE(NEW.id, OLD.id)));
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_contact_part() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(home_day_version_owners_of_contact(COALESCE(NEW.contact_id, OLD.contact_id)));
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_self() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(ARRAY[NEW.id]);
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION home_day_version_dismissal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM bump_home_day_version(ARRAY[COALESCE(NEW.user_id, OLD.user_id)]);
    RETURN NULL;
END $$;

DROP TRIGGER IF EXISTS home_day_version_deal ON deal;
CREATE TRIGGER home_day_version_deal AFTER INSERT OR UPDATE OR DELETE ON deal
    FOR EACH ROW EXECUTE FUNCTION home_day_version_deal();
DROP TRIGGER IF EXISTS home_day_version_activity ON activity;
CREATE TRIGGER home_day_version_activity AFTER INSERT OR UPDATE OR DELETE ON activity
    FOR EACH ROW EXECUTE FUNCTION home_day_version_activity();
DROP TRIGGER IF EXISTS home_day_version_link ON activity_link;
CREATE TRIGGER home_day_version_link AFTER INSERT OR UPDATE OR DELETE ON activity_link
    FOR EACH ROW EXECUTE FUNCTION home_day_version_link();
DROP TRIGGER IF EXISTS home_day_version_lead ON lead;
CREATE TRIGGER home_day_version_lead AFTER INSERT OR UPDATE OR DELETE ON lead
    FOR EACH ROW EXECUTE FUNCTION home_day_version_lead();
DROP TRIGGER IF EXISTS home_day_version_company ON company;
CREATE TRIGGER home_day_version_company AFTER UPDATE OF owner_id ON company
    FOR EACH ROW WHEN (old.owner_id IS DISTINCT FROM new.owner_id) EXECUTE FUNCTION home_day_version_company();
DROP TRIGGER IF EXISTS home_day_version_advice ON deal_advice;
CREATE TRIGGER home_day_version_advice AFTER INSERT OR UPDATE OR DELETE ON deal_advice
    FOR EACH ROW EXECUTE FUNCTION home_day_version_advice();

DROP TRIGGER IF EXISTS home_day_version_team ON team;
CREATE TRIGGER home_day_version_team AFTER INSERT OR UPDATE OR DELETE ON team
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_team_membership ON team_membership;
CREATE TRIGGER home_day_version_team_membership AFTER INSERT OR UPDATE OR DELETE ON team_membership
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_role_assignment ON role_assignment;
CREATE TRIGGER home_day_version_role_assignment AFTER INSERT OR UPDATE OR DELETE ON role_assignment
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_record_grant ON record_grant;
CREATE TRIGGER home_day_version_record_grant AFTER INSERT OR UPDATE OR DELETE ON record_grant
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_contact_consent ON contact_consent;
CREATE TRIGGER home_day_version_contact_consent AFTER INSERT OR UPDATE OR DELETE ON contact_consent
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();

DROP TRIGGER IF EXISTS home_day_version_role ON role;
CREATE TRIGGER home_day_version_role AFTER INSERT OR UPDATE OR DELETE ON role
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_field_mask ON field_mask;
CREATE TRIGGER home_day_version_field_mask AFTER INSERT OR UPDATE OR DELETE ON field_mask
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_stage ON stage;
CREATE TRIGGER home_day_version_stage AFTER INSERT OR UPDATE OR DELETE ON stage
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fx_rate ON fx_rate;
CREATE TRIGGER home_day_version_fx_rate AFTER INSERT OR UPDATE OR DELETE ON fx_rate
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_setting ON setting;
CREATE TRIGGER home_day_version_setting AFTER INSERT OR UPDATE ON setting
    FOR EACH ROW WHEN (new.key LIKE 'installation.%') EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_setting_removed ON setting;
CREATE TRIGGER home_day_version_setting_removed AFTER DELETE ON setting
    FOR EACH ROW WHEN (old.key LIKE 'installation.%') EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_user_self ON app_user;
CREATE TRIGGER home_day_version_user_self AFTER UPDATE OF locale, timezone, timezone_chosen, work_days, work_start_minute, work_end_minute ON app_user
    FOR EACH ROW EXECUTE FUNCTION home_day_version_self();
DROP TRIGGER IF EXISTS home_day_version_user_name ON app_user;
CREATE TRIGGER home_day_version_user_name AFTER UPDATE OF display_name ON app_user
    FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_contact ON contact;
CREATE TRIGGER home_day_version_contact AFTER UPDATE OF full_name, address_country, archived_at, owner_id OR DELETE ON contact
    FOR EACH ROW EXECUTE FUNCTION home_day_version_contact();
DROP TRIGGER IF EXISTS home_day_version_contact_email ON contact_email;
CREATE TRIGGER home_day_version_contact_email AFTER INSERT OR UPDATE OR DELETE ON contact_email
    FOR EACH ROW EXECUTE FUNCTION home_day_version_contact_part();
DROP TRIGGER IF EXISTS home_day_version_contact_phone ON contact_phone;
CREATE TRIGGER home_day_version_contact_phone AFTER INSERT OR UPDATE OR DELETE ON contact_phone
    FOR EACH ROW EXECUTE FUNCTION home_day_version_contact_part();
DROP TRIGGER IF EXISTS home_day_version_dismissal ON deal_move_dismissal;
CREATE TRIGGER home_day_version_dismissal AFTER INSERT OR UPDATE OR DELETE ON deal_move_dismissal
    FOR EACH ROW EXECUTE FUNCTION home_day_version_dismissal();

-- Who may read an activity, a deal or a lead also follows reach changes the
-- precise triggers above do not see: audiences, mailbox sharing, imports,
-- participants, scrubs, domains, identity merges and first links. Each trigger
-- below mirrors one home_read_fence trigger of the retired Home cache and
-- raises every seller, so a held tag cannot outlive a narrowing of reach.
CREATE OR REPLACE FUNCTION home_day_version_on_first_link() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF EXISTS (
        SELECT 1
          FROM (SELECT DISTINCT activity_id FROM added_links) n
          JOIN activity a ON a.id = n.activity_id AND a.created_at < now()
         WHERE (SELECT count(*) FROM activity_link l WHERE l.activity_id = n.activity_id)
             = (SELECT count(*) FROM added_links al WHERE al.activity_id = n.activity_id)
    ) THEN
        PERFORM bump_home_day_version_all();
    END IF;
    RETURN NULL;
END $$;
DROP TRIGGER IF EXISTS home_day_version_fence_activity_reach ON activity;
CREATE TRIGGER home_day_version_fence_activity_reach AFTER UPDATE ON activity FOR EACH ROW WHEN (((old.audience IS DISTINCT FROM new.audience) OR ((old.restricted_at IS NULL) AND (new.restricted_at IS NOT NULL)) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)) OR (old.assignee_id IS DISTINCT FROM new.assignee_id) OR ((old.sent_by_colleague IS NOT NULL) AND (old.sent_by_colleague IS DISTINCT FROM new.sent_by_colleague)) OR (old.captured_by IS DISTINCT FROM new.captured_by) OR (old.source_system IS DISTINCT FROM new.source_system) OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_audience_member ON activity_audience_member;
CREATE TRIGGER home_day_version_fence_audience_member AFTER DELETE OR UPDATE ON activity_audience_member FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_commitment_admission ON activity_commitment_admission;
CREATE TRIGGER home_day_version_fence_commitment_admission AFTER INSERT ON activity_commitment_admission FOR EACH ROW WHEN (((new.outcome = 'source_unavailable'::text) OR (new.renewed_by IS NOT NULL))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_commitment_admission_change ON activity_commitment_admission;
CREATE TRIGGER home_day_version_fence_commitment_admission_change AFTER UPDATE ON activity_commitment_admission FOR EACH ROW WHEN ((((new.outcome = 'source_unavailable'::text) AND (old.outcome IS DISTINCT FROM new.outcome)) OR ((new.renewed_by IS NOT NULL) AND (old.renewed_by IS DISTINCT FROM new.renewed_by)) OR ((old.summary <> ''::text) AND (new.summary = ''::text)) OR ((old.source_quote <> ''::text) AND (new.source_quote = ''::text)) OR ((old.meaning IS NOT NULL) AND (new.meaning IS NULL)) OR (old.source_activity_id IS DISTINCT FROM new.source_activity_id) OR (old.locator IS DISTINCT FROM new.locator))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_first_link ON activity_link;
CREATE TRIGGER home_day_version_fence_first_link AFTER INSERT ON activity_link REFERENCING NEW TABLE AS added_links FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_on_first_link();
DROP TRIGGER IF EXISTS home_day_version_fence_link_change ON activity_link;
CREATE TRIGGER home_day_version_fence_link_change AFTER UPDATE ON activity_link FOR EACH ROW WHEN (((old.activity_id IS DISTINCT FROM new.activity_id) OR (old.contact_id IS DISTINCT FROM new.contact_id) OR (old.company_id IS DISTINCT FROM new.company_id) OR (old.deal_id IS DISTINCT FROM new.deal_id) OR (old.lead_id IS DISTINCT FROM new.lead_id) OR (old.project_id IS DISTINCT FROM new.project_id))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_link_removed ON activity_link;
CREATE TRIGGER home_day_version_fence_link_removed AFTER DELETE ON activity_link FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_participant ON activity_participant;
CREATE TRIGGER home_day_version_fence_participant AFTER UPDATE ON activity_participant FOR EACH ROW WHEN (((old.user_id IS NOT NULL) AND ((old.user_id IS DISTINCT FROM new.user_id) OR (old.activity_id IS DISTINCT FROM new.activity_id) OR ((old.address IS NOT NULL) AND (new.address IS NULL)) OR ((old.contact_id IS NOT NULL) AND (new.contact_id IS NULL)) OR ((old.channel_user_id IS NOT NULL) AND (new.channel_user_id IS NULL))))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_participant_removed ON activity_participant;
CREATE TRIGGER home_day_version_fence_participant_removed AFTER DELETE ON activity_participant FOR EACH ROW WHEN ((old.user_id IS NOT NULL)) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_identity ON app_user;
CREATE TRIGGER home_day_version_fence_identity AFTER UPDATE OF merged_into_user_id, email_domain_folded ON app_user FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_scrub ON audit_log;
CREATE TRIGGER home_day_version_fence_scrub AFTER INSERT ON audit_log FOR EACH ROW WHEN ((new.action = ANY (ARRAY['erase'::text, 'anonymize'::text, 'restrict'::text]))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_shared_mailbox_readers ON capture_connection;
CREATE TRIGGER home_day_version_fence_shared_mailbox_readers AFTER UPDATE OF reader_team_id, mail_posture ON capture_connection FOR EACH ROW WHEN (((old.reader_team_id IS DISTINCT FROM new.reader_team_id) OR (old.mail_posture IS DISTINCT FROM new.mail_posture))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_capture_import ON capture_import;
CREATE TRIGGER home_day_version_fence_capture_import AFTER UPDATE ON capture_import FOR EACH ROW WHEN (((old.user_id IS DISTINCT FROM new.user_id) OR (old.activity_id IS DISTINCT FROM new.activity_id) OR (old.connection_id IS DISTINCT FROM new.connection_id))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_capture_import_removed ON capture_import;
CREATE TRIGGER home_day_version_fence_capture_import_removed AFTER DELETE ON capture_import FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_business_connection ON channel_connection;
CREATE TRIGGER home_day_version_fence_business_connection AFTER UPDATE ON channel_connection FOR EACH ROW WHEN (((old.status IS DISTINCT FROM new.status) OR (old.archived_at IS DISTINCT FROM new.archived_at) OR (old.seat_id IS DISTINCT FROM new.seat_id) OR (old.ownership IS DISTINCT FROM new.ownership))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_company_reach ON company;
CREATE TRIGGER home_day_version_fence_company_reach AFTER UPDATE ON company FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR (old.visibility IS DISTINCT FROM new.visibility) OR (old.is_anchor IS DISTINCT FROM new.is_anchor) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_company_domain ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain AFTER UPDATE ON company_domain FOR EACH ROW WHEN (((old.domain_folded IS DISTINCT FROM new.domain_folded) OR (old.company_id IS DISTINCT FROM new.company_id) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_company_domain_removed ON company_domain;
CREATE TRIGGER home_day_version_fence_company_domain_removed AFTER DELETE ON company_domain FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_contact_reach ON contact;
CREATE TRIGGER home_day_version_fence_contact_reach AFTER UPDATE ON contact FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR (old.visibility IS DISTINCT FROM new.visibility) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_deal_owner ON deal;
CREATE TRIGGER home_day_version_fence_deal_owner AFTER UPDATE ON deal FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_lead_owner ON lead;
CREATE TRIGGER home_day_version_fence_lead_owner AFTER UPDATE ON lead FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_project_owner ON project;
CREATE TRIGGER home_day_version_fence_project_owner AFTER UPDATE ON project FOR EACH ROW WHEN (((old.owner_id IS DISTINCT FROM new.owner_id) OR ((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_record_grant ON record_grant;
CREATE TRIGGER home_day_version_fence_record_grant AFTER DELETE OR UPDATE ON record_grant FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_authority ON report_projection_fence;
CREATE TRIGGER home_day_version_fence_authority AFTER UPDATE ON report_projection_fence FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_team_archived ON team;
CREATE TRIGGER home_day_version_fence_team_archived AFTER UPDATE OF archived_at ON team FOR EACH ROW WHEN (((old.archived_at IS NULL) AND (new.archived_at IS NOT NULL))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_team_membership_moved ON team_membership;
CREATE TRIGGER home_day_version_fence_team_membership_moved AFTER UPDATE OF team_id, user_id ON team_membership FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_team_membership_removed ON team_membership;
CREATE TRIGGER home_day_version_fence_team_membership_removed AFTER DELETE ON team_membership FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_workspace_domain ON workspace_email_domain;
CREATE TRIGGER home_day_version_fence_workspace_domain AFTER UPDATE ON workspace_email_domain FOR EACH ROW WHEN (((old.domain IS DISTINCT FROM new.domain) OR (old.verified AND (NOT new.verified)))) EXECUTE FUNCTION home_day_version_everyone();
DROP TRIGGER IF EXISTS home_day_version_fence_workspace_domain_removed ON workspace_email_domain;
CREATE TRIGGER home_day_version_fence_workspace_domain_removed AFTER DELETE ON workspace_email_domain FOR EACH STATEMENT EXECUTE FUNCTION home_day_version_everyone();
