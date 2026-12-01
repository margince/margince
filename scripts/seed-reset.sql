-- seed-reset.sql — clear the demo installation's RECORDS so `make seed-dev`
-- can fill it again. Run by `make seed-reset` against the compose stack's
-- Postgres.
--
-- What it deletes: every base table in `public` except the preserved set below.
-- What it keeps: the installation itself — its company, its contacts, its roles
-- and sessions, its configuration and its append-only ledgers — so the stack is
-- usable the moment this finishes. `make seed-dev` runs straight afterwards with
-- no restart, because the admin it logs in as is still there.
--
-- IT NO LONGER DELETES THE COMPANY. It used to, and the recovery then depended
-- on the API re-bootstrapping the company from margince.yaml at its NEXT
-- boot — so a reset against a running stack left seed-dev with no company to
-- seed into and nothing saying why. The company is a row of installation_state,
-- a table the reset empties like any other, so the rows that name the company
-- are copied aside first and written back last.
--
-- THE PRESERVED SET IS THE WHOLE DEFINITION, and it is the same one the
-- in-product data reset uses: internal/compose/datasweep.go's
-- preservedResetTables. backend/gates/seedresetparity_test.go holds the two
-- equal in both directions, because two answers to "what survives a reset" is
-- how a dev database and a customer's diverge quietly. The reasoning for each
-- entry lives there, next to the code that acts on it, rather than being
-- restated here where it would drift.
--
-- session_replication_role = replica disables FK enforcement and triggers for
-- the duration, so the deletes are order-independent. Requires superuser (the
-- compose stack's margince_owner is one).

BEGIN;

SET LOCAL session_replication_role = replica;

CREATE TEMP TABLE kept_installation_state ON COMMIT DROP AS
  SELECT key, value FROM installation_state
   WHERE key IN ('installation_company', 'stored_key_workspace', 'installation_trial', 'archived_predecessor');

DO $$
DECLARE
  t       text;
  targets int;
  -- Mirrored from internal/compose/datasweep.go. Sorted, and held equal to it by
  -- backend/gates/seedresetparity_test.go — edit neither side alone.
  preserved text[] := ARRAY[
    'activity_kind',
    'activity_own_sent_mail_repair_cutoff',
    'activity_retention_evidence',
    'ai_call_config',
    'app_user',
    'audit_log',
    'stored_object_intent',
    'activity_review_template',
    'auth_token',
    'channel_provider',
    'language',
    'communication_instruction',
    'currency_minor_digits',
    'data_task_run',
    'deal_acquisition_source',
    'deal_loss_reason',
    'embed_store_binding',
    'consent_text_version',
    'event_outbox',
    'home_read_fence',
    'lead_disqualify_reason',
    'lead_origin',
    'legal_entity',
    'legal_entity_member',
    'maskable_field',
    'oauth_client',
    'oauth_grant',
    'oauth_refresh_token',
    'partner_stage',
    'passport',
    'project_health_assessment',
    'record_role',
    'report_projection_fence',
    'role',
    'role_assignment',
    'sdr_handoff_reason',
    'session',
    'setting',
    'system_log',
    'tax_rate',
    'team',
    'team_membership',
    'vault_secret'
  ];
BEGIN
  -- The corpus is asserted before anything is deleted. A derivation that
  -- silently found nothing would report success over an untouched database —
  -- under-recognition, and indistinguishable from a reset that worked.
  SELECT count(*) INTO targets
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname = 'public'
    AND c.relkind = 'r'
    AND c.relname NOT LIKE 'schema\_migrations%'
    AND c.relname NOT LIKE 'river\_%'
    AND NOT (c.relname = ANY(preserved));

  IF targets = 0 THEN
    RAISE EXCEPTION 'seed-reset: no table in public is a reset target — every one is either preserved, a migration ledger or River''s. That means the preserved list has grown to cover the whole schema, which is a mistake in the list rather than a database with nothing in it.';
  END IF;

  FOR t IN
    SELECT c.relname
    FROM pg_class c
    JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname = 'public'
      AND c.relkind = 'r'
      AND c.relname NOT LIKE 'schema\_migrations%'
      AND c.relname NOT LIKE 'river\_%'
      AND NOT (c.relname = ANY(preserved))
    ORDER BY c.relname
  LOOP
    EXECUTE format('DELETE FROM %I', t);
  END LOOP;

  INSERT INTO installation_state (key, value)
  SELECT key, value FROM kept_installation_state
  ON CONFLICT (key) DO NOTHING;

  -- activity_retention_evidence is preserved above in the sense datasweep.go's
  -- own comment gives that word: "not a target", never "kept". In the
  -- in-product reset it goes only through activity's ON DELETE CASCADE, which
  -- fires because that path deletes as an ordinary role and cannot disable FK
  -- enforcement. This script can and does (session_replication_role = replica,
  -- for every table above), which is exactly what suppresses that cascade —
  -- `activity` was just emptied by the loop, but the evidence rows that
  -- substantiated its rows are left behind, now naming activity ids that no
  -- longer exist. The frozen trigger that would normally refuse a direct
  -- DELETE is itself a trigger, and replica mode suppresses it the same way it
  -- suppresses the cascade, so the explicit delete below runs unrefused. The
  -- NOT EXISTS keeps its meaning identical to the cascade's: gone only with
  -- the activity it substantiates.
  DELETE FROM activity_retention_evidence are
   WHERE NOT EXISTS (SELECT 1 FROM activity a WHERE a.id = are.activity_id);

  -- communication_instruction is the SAME shape one column over: preserved
  -- above because its own trigger refuses every direct DELETE unconditionally
  -- ("a communication instruction is the record of a decision and is never
  -- deleted") — but that trigger is suppressed by replica mode exactly like
  -- activity_retention_evidence's own, and so is communication_review's
  -- ON DELETE CASCADE into it. Without this statement, sweeping
  -- communication_review above would leave every instruction behind, now
  -- naming a review that no longer exists — silently, since replica mode
  -- means neither the FK nor the trigger would raise to say so.
  --
  -- The in-product reset has no equivalent answer: it runs as the
  -- application role, which cannot disable the trigger, so the same cascade
  -- there aborts the whole reset instead of orphaning anything — tracked as
  -- margince#5287, a product decision this script is not the place to make
  -- on its own.
  DELETE FROM communication_instruction ci
   WHERE NOT EXISTS (SELECT 1 FROM communication_review cr WHERE cr.id = ci.review_id);

  -- project_health_assessment is the SAME shape as activity_retention_evidence
  -- above: its own trigger refuses a direct DELETE while the project it
  -- judged still exists, and this script's replica mode suppresses both that
  -- trigger and project's ON DELETE CASCADE into it. Without this statement,
  -- sweeping `project` above would leave every assessment behind, now naming
  -- a project that no longer exists.
  DELETE FROM project_health_assessment pha
   WHERE NOT EXISTS (SELECT 1 FROM project p WHERE p.id = pha.project_id);

  -- event_outbox is preserved the same way: "not a target" of the generic
  -- sweep, never "kept" outright. Clearing it here removes only the DATABASE
  -- rows — it is not the guarantee the in-product reset gives. The relay
  -- (platform/events.Relay) polls and publishes independently of this script
  -- and this transaction: it can claim and XADD a row between this script's
  -- start and this DELETE, and by the time the row is gone from Postgres the
  -- event is already on the stream, naming a record this same transaction is
  -- deleting. A subscriber then works an event against a row that no longer
  -- exists. This script has no way to quiesce the relay first, so against a
  -- LIVE compose stack it cannot promise a clean reset of in-flight events —
  -- only stop the worker/relay before running this if that residue matters,
  -- or expect a consumer to see a handful of not-found records after a reset.
  DELETE FROM event_outbox;

  -- The fence triggers are off under replica, so the reset advances it itself:
  -- every cached Home answer was read from the records just removed.
  UPDATE home_read_fence SET generation = generation + 1;

  RAISE NOTICE 'seed-reset: cleared % record table(s); the installation, its contacts and its configuration are untouched — run make seed-dev to fill it', targets;
END $$;

COMMIT;
