// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/consent"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/blobstore"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/deployconfig"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/originalstore"
	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TestSweepWorkspaceDataClearsDomainKeepsIdentity is the reset engine's core
// behavioural proof: domain rows are gone, identity survives, and the
// append-only audit ledger is untouched by the sweep it is itself gated by.
func TestSweepWorkspaceDataClearsDomainKeepsIdentity(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()

	ctx = originalstore.Bind(ctx, e.DB(), blobstore.NewMemory())
	if err := e.DB().Tx(ctx, func(tx pgx.Tx) error {
		_, err := capture.InsertRawCaptureTx(ctx, tx, capture.RawRecord{
			SourceSystem: "telegram", SourceID: "reset-original",
			Payload: []byte(`{"text":"` + strings.Repeat("a", originalstore.InlineLimit) + `"}`),
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	contact := e.SeedContact(t, "Alice", nil)
	e.WsExec(t, `INSERT INTO attachment(entity_type,entity_id,filename,storage_key,source,captured_by)
 VALUES('contact',$1,'reset.txt','reset/attachment','manual','human:test')`, contact)
	direction, subject := "inbound", "Signature source"
	mail, _, err := e.Activities.LogActivity(ctx, activities.LogActivityInput{
		Kind: "email", Direction: &direction, Subject: &subject, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Contacts.MarkSignatureRead(principal.SystemActing(ctx, "system:test"), ids.From[ids.ContactKind](contact), ids.UUID(mail.Id), 1, contacts.SignatureRead{}, contacts.SignatureWork{}); err != nil {
		t.Fatal(err)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM contact_signature_enrich_state WHERE activity_id IS NOT NULL"); got != 1 {
		t.Fatalf("signature read fixture = %d, want 1", got)
	}

	e.SeedCompany(t, "Acme", nil)
	engine, err := newDataTaskEngine(e.Pool, "test", func() time.Time { return clocktest.Now(t) })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(principal.SystemActing(ctx, "system:test")); err != nil {
		t.Fatal(err)
	}

	err = database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		tables, err := resetTargetTables(ctx, tx)
		if err != nil {
			return err
		}
		return sweepWorkspaceData(ctx, tx, tables)
	})
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}

	if got := e.WsCount(t, "SELECT count(*) FROM attachment"); got != 0 {
		t.Fatalf("reset kept file rows: %d", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM stored_object_intent WHERE kind='attachment' AND storage_key='reset/attachment'"); got != 1 {
		t.Fatalf("reset lost the file's cleanup intent: %d", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM stored_object_intent WHERE kind = 'raw_original'"); got != 1 {
		t.Fatalf("reset lost the original object's cleanup authority: %d", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM raw_capture"); got != 0 {
		t.Fatalf("reset kept original rows: %d", got)
	}

	expectedSteps := 0
	for _, task := range dataTaskCatalog(e.Pool, func() time.Time { return clocktest.Now(t) }) {
		expectedSteps += len(task.Steps)
	}
	if expectedSteps == 0 {
		t.Fatal("correction catalog is empty")
	}
	if got := e.WsCount(t, "SELECT count(*) FROM data_task_run"); got != expectedSteps {
		t.Fatalf("reset erased correction progress: %d", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM contact"); got != 0 {
		t.Errorf("contact count after sweep = %d, want 0", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM company"); got != 0 {
		t.Errorf("company count after sweep = %d, want 0", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM contact_signature_enrich_state"); got != 0 {
		t.Errorf("signature requests after reset = %d, want 0", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM activity"); got != 0 {
		t.Errorf("mail after reset = %d, want 0", got)
	}
	// The harness seeds four humans (Rep1, Rep2, Rep3 and the admin seat);
	// identity must survive a reset untouched.
	if got := e.WsCount(t, "SELECT count(*) FROM app_user"); got != 4 {
		t.Errorf("app_user count after sweep = %d, want 4 (identity preserved)", got)
	}
	// SeedContact/SeedCompany each wrote an audit_log row as a side effect of the
	// store write shape; the ledger is append-only and must survive the sweep.
	if got := e.WsCount(t, "SELECT count(*) FROM audit_log"); got < 1 {
		t.Errorf("audit_log count after sweep = %d, want >= 1 (ledger preserved)", got)
	}
}

// TestPreserveSetIntegrity is the fitness rail for the mass delete, and it
// carries more weight than it used to. The sweep no longer derives its targets
// from the presence of a workspace_id column — it deletes everything the
// preserve set does not name — so a stale entry there is not a table that keeps
// an extra column, it is a table that gets emptied.
//
// Both halves matter: every preserved name must still be a real base table (a
// rename or drop leaves the list pointing at nothing while the table it meant
// to protect is swept), and no preserved table may appear among the targets.
// Derived from information_schema, independent of resetTargetTables' own
// pg_catalog query, so it genuinely fails on drift rather than agreeing with
// the code under test.
func TestPreserveSetIntegrity(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT table_name FROM information_schema.tables
			WHERE table_schema = 'public' AND table_type = 'BASE TABLE'`)
		if err != nil {
			return err
		}
		existing := map[string]bool{}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				rows.Close()
				return err
			}
			existing[n] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for name := range preservedResetTables {
			if !existing[name] {
				t.Errorf("preserved table %q is not a current base table (renamed/dropped?) — the list protects nothing and the table it named is swept", name)
			}
		}
		targets, err := resetTargetTables(ctx, tx)
		if err != nil {
			return err
		}
		for _, tgt := range targets {
			if preservedResetTables[tgt] {
				t.Errorf("preserved table %q appears in the sweep target set", tgt)
			}
		}
		return nil
	}); err != nil {
		t.Fatalf("integrity query: %v", err)
	}
}

// TestClearWorkspaceOutboxEmptiesTheStagedEvents is the reset's outbox half: a
// reset that left staged events behind would ship events naming rows it had
// just deleted.
//
// It used to assert that a foreign workspace's rows SURVIVED, and the delete
// matched on the envelope's tenant to do it. The envelope carries no tenant now
// (ADR-0091 §6) and an installation holds one, so there is no other tenant's
// event to spare — every staged row belongs to the installation being reset.
func TestClearWorkspaceOutboxEmptiesTheStagedEvents(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	e.WsExec(t, `INSERT INTO event_outbox (stream, envelope) VALUES ('t', jsonb_build_object('type', 'x'))`)

	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return clearWorkspaceOutbox(ctx, tx)
	}); err != nil {
		t.Fatalf("clear: %v", err)
	}

	if n := e.WsCount(t, `SELECT count(*) FROM event_outbox`); n != 0 {
		t.Fatalf("staged outbox rows after the reset = %d, want 0", n)
	}
}

// TestResetRunRestoresBootstrapState is the orchestration's end-to-end
// proof: a wrong confirmation is rejected without touching data, and the
// correct one sweeps the domain, re-seeds module defaults exactly as
// bootstrap does, preserves identity, and leaves one audit_log row
// recording the reset itself.
func TestResetRunRestoresBootstrapState(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	e.SeedContact(t, "Alice", nil)
	e.WsExec(t, `INSERT INTO installation_state (key, value) VALUES ('archived_predecessor', '{"archived_companies": 1}')`)
	// An install that replaced its company has stored keys under an older id than
	// the live company's, so the reset must keep the two apart.
	storedBefore := e.WsScalar(t, `UPDATE installation_state SET value = jsonb_build_object('id', uuidv7()) WHERE key = 'stored_key_workspace' RETURNING value->>'id'`)
	// A pre-reset staged event, marked by its stream so the seeders' own outbox
	// writes cannot be mistaken for it: the run must leave nothing for the relay
	// to ship into the streams it purges.
	e.WsExec(t, `INSERT INTO event_outbox (stream, envelope) VALUES ('pre-reset', jsonb_build_object('workspace_id', $1::text))`, e.WS)

	h := dataResetHandlers{
		pool:             e.Pool,
		schemaPool:       nil,
		seeds:            deployconfig.Seeds{},
		dataResetAllowed: true,
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
	}

	if _, err := h.run(ctx, "wrong"); !errors.Is(err, errResetConfirmationMismatch) {
		t.Fatalf("bad confirmation: want errResetConfirmationMismatch, got %v", err)
	}
	// The rejected attempt must not have touched anything.
	if got := e.WsCount(t, "SELECT count(*) FROM contact"); got != 1 {
		t.Fatalf("contact count after rejected reset = %d, want 1 (untouched)", got)
	}

	sum, err := h.run(ctx, "Authz")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if sum.TablesCleared == 0 {
		t.Fatal("expected some tables cleared")
	}
	if got := e.WsCount(t, "SELECT count(*) FROM contact"); got != 0 {
		t.Errorf("contact count after reset = %d, want 0", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM stage"); got < 1 {
		t.Errorf("stage count after reset = %d, want >= 1 (pipeline re-seeded)", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM app_user"); got != 4 {
		t.Errorf("app_user count after reset = %d, want 4 (identity preserved)", got)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM audit_log WHERE action='reset_data'"); got != 1 {
		t.Errorf("audit_log reset_data rows = %d, want 1", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM event_outbox WHERE stream = 'pre-reset'`); got != 0 {
		t.Errorf("pre-reset staged events = %d, want 0 — the relay would ship them into the streams the reset just purged", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM installation_state WHERE key IN ('installation_company', 'stored_key_workspace', 'installation_trial', 'archived_predecessor')`); got != 4 {
		t.Errorf("installation facts after reset = %d, want 4 — the company, stored keys, the trial start and the archived-company warning outlive a reset", got)
	}
	if got := e.WsScalar(t, `SELECT value->>'id' FROM installation_state WHERE key = 'installation_company'`); got != e.WS.String() {
		t.Errorf("company after reset = %s, want the id it had, %s", got, e.WS)
	}
	if got := e.WsScalar(t, `SELECT value->>'id' FROM installation_state WHERE key = 'stored_key_workspace'`); got != storedBefore {
		t.Errorf("stored-key id after reset = %s, want the id it had, %s", got, storedBefore)
	}
}

// TestDropResetCustomFieldColumns proves the DDL finalize in isolation — a
// fake cf_* column added directly via the owner pool (standing in for a
// customfields definition that outlived a reset) is dropped, without
// exercising the full customfields engine.
func TestDropResetCustomFieldColumns(t *testing.T) {
	t.Parallel()
	sp := integration.SchemaPool(t)
	ctx := context.Background()

	if _, err := sp.Exec(ctx, `ALTER TABLE contact ADD COLUMN cf_zzz text`); err != nil {
		t.Fatalf("seeding fake cf_ column: %v", err)
	}

	if err := dropResetCustomFieldColumns(ctx, sp); err != nil {
		t.Fatalf("dropResetCustomFieldColumns: %v", err)
	}

	var remaining int
	if err := sp.QueryRow(ctx, `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND column_name LIKE 'cf\_%'`).Scan(&remaining); err != nil {
		t.Fatalf("checking remaining cf_ columns: %v", err)
	}
	if remaining != 0 {
		t.Errorf("remaining cf_ columns = %d, want 0", remaining)
	}
}

// TestSweepTargetsCarryNoDeleteBlockingTrigger: a table the sweep targets must
// not carry a DELETE trigger that guards it. Such a table left out of
// preservedResetTables aborts the sweep or is wiped against its guard's intent.
// The preserve-set check cannot see that, so this test fails on it instead.
// deleteGuardedSweepTargets are the sweep targets whose DELETE-firing trigger
// does NOT protect the table as a whole, and why sweeping them is still safe.
//
// The gate below cannot tell the two shapes apart from the catalog alone. An
// append-only ledger refuses every delete, and belongs in preservedResetTables.
// A row-conditional hold refuses deletes for SOME rows and is not a protected
// store — preserving it would exempt a table the reset exists to clear. So the
// second shape is classified here, with what the reset owes it.
//
// Keyed "<table> <trigger>", on the PAIR the gate reports, because a table-keyed
// entry ratifies the category rather than the instance: it clears the trigger it
// was written for AND every DELETE trigger added to that table afterwards,
// including one that really does block. Each trigger earns its own line.
// settlementEvidenceShare is the reason for the settlement evidence triggers.
const settlementEvidenceShare = "the settlement evidence generation, not a guard: it takes a shared advisory lock on the deleted row's conversation keys and refuses no delete. A reset waits only while a settlement verdict holds the same conversation, for that verdict's short transaction"

const replySettledClear = "clears the reply-settled stamps on the deleted rows' threads so the stamping job reads them again, and refuses no delete. Its UPDATE skips restricted rows, so the restricted-row guard never fires; the sweep deletes every stamped message too, so no stale stamp survives a reset"

const strengthDatesRecompute = "recomputes the stored strength dates of the contacts the deleted rows reached, and refuses no delete; `contact` is not preserved, so the sweep deletes those rows too and the recompute is discarded with them"

const homeDayVersionRaise = "raises the Home day version counters in the deleting transaction and refuses no delete; each writer touches only the rows of its own backend, so a reset waits for no one, and a reset must end every cached Home answer"

const homePriorityOrderSaved = "saves the reader's own order from the deleted review and refuses no delete. The saved row hangs on the review's agent_standing_grant, which the sweep deletes too: the row goes with its grant, and once the grant is gone none is saved"

var deleteGuardedSweepTargets = gatekit.Waive(map[string]string{
	"activity home_day_version_activity":                                     homeDayVersionRaise,
	"activity_reader_state home_day_version_reader_state":                    homeDayVersionRaise,
	"activity_audience_member home_day_version_fence_audience_member":        homeDayVersionRaise,
	"activity_link home_day_version_fence_link_removed":                      homeDayVersionRaise,
	"activity_link home_day_version_link":                                    homeDayVersionRaise,
	"activity_participant home_day_version_fence_participant_removed":        homeDayVersionRaise,
	"agent_standing_grant home_day_version_review_removed":                   homeDayVersionRaise,
	"capture_import home_day_version_fence_capture_import_removed":           homeDayVersionRaise,
	"comms_outbound home_day_version_delivery":                               homeDayVersionRaise,
	"company_domain home_day_version_fence_company_domain_removed":           homeDayVersionRaise,
	"contact home_day_version_contact":                                       homeDayVersionRaise,
	"contact_consent home_day_version_contact_consent_delete":                homeDayVersionRaise,
	"contact_email home_day_version_contact_email":                           homeDayVersionRaise,
	"contact_phone home_day_version_contact_phone":                           homeDayVersionRaise,
	"deal home_day_version_deal":                                             homeDayVersionRaise,
	"deal_advice home_day_version_advice":                                    homeDayVersionRaise,
	"deal_move_dismissal home_day_version_dismissal":                         homeDayVersionRaise,
	"deal_stage_history home_day_version_stage_history":                      homeDayVersionRaise,
	"field_mask home_day_version_field_mask":                                 homeDayVersionRaise,
	"fx_rate home_day_version_fx_rate":                                       homeDayVersionRaise,
	"home_layout home_day_version_layout":                                    homeDayVersionRaise,
	"mail_choice home_day_version_mail_choice":                               homeDayVersionRaise,
	"offer home_day_version_offer":                                           homeDayVersionRaise,
	"offer_line_item home_day_version_offer_line":                            homeDayVersionRaise,
	"home_review save_home_priority_order":                                   homePriorityOrderSaved,
	"lead home_day_version_lead_delete":                                      homeDayVersionRaise,
	"lead_score_history home_day_version_lead_score_delete":                  homeDayVersionRaise,
	"lead_manual_signal home_day_version_lead_signal_delete":                 homeDayVersionRaise,
	"record_grant home_day_version_fence_record_grant":                       homeDayVersionRaise,
	"stage home_day_version_stage":                                           homeDayVersionRaise,
	"workspace_email_domain home_day_version_fence_workspace_domain_removed": homeDayVersionRaise,
	"attachment attachment_deleted_object":                                   "records removed file keys and refuses no delete; reset preserves stored_object_intent so the cleanup worker can remove their bytes",
	"raw_capture raw_original_object_retired":                                "records retired object keys and refuses no delete; reset preserves stored_object_intent so the cleanup worker can remove their bytes",
	"activity reopen_deleted_signature_source":                               "Maintains signature read requests and refuses no delete. Reset removes the contacts and their requests by cascade; TestSweepWorkspaceDataClearsDomainKeepsIdentity proves it with an actual mail source and read watermark.",
	// TestAResetLeavesNoFactRevision checks the counter cascade.
	"company deleted_company_drops_evidence":                          "deletes the swept companies' evidence rows from field_provenance and refuses no delete, as the typed tables' cascade did",
	"field_provenance trg_deleted_company_evidence_counts_revision":   "counts a company's fact writes and refuses no delete; the counter rows cascade with their company, so a reset leaves none",
	"contact deleted_contact_drops_evidence":                          "deletes the swept contacts' evidence rows from field_provenance and refuses no delete, as the typed tables' cascade did",
	"record_grant home_read_fence_record_grant":                       "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"activity_audience_member home_read_fence_audience_member":        "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"activity_link home_read_fence_link_removed":                      "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"activity_participant home_read_fence_participant_removed":        "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"capture_import home_read_fence_capture_import_removed":           "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"company_domain home_read_fence_company_domain_removed":           "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"workspace_email_domain home_read_fence_workspace_domain_removed": "advances the preserved Home fence at commit and refuses no delete; a reset must end every cached Home answer",
	"field_mask report_authority_field_mask":                          "Locks the preserved report fence and refuses no delete.",
	"field_mask changed_authority_field_mask_delete":                  "Advances the preserved projection fence once per statement and refuses no delete; reset must invalidate publications that began under the old field masks.",
	// Not a protected table: the guard refuses a DELETE only while a row carries
	// `restricted_at`, which is a statutory hold on that one record. Preserving
	// `activity` would leave every conversation behind on a reset whose whole
	// purpose is to clear them.
	//
	// Nothing can set `restricted_at` today — the trigger requires evidence in
	// activity_retention_evidence first, and no writer for that table exists yet
	// (#1557) — so the sweep cannot currently meet a held row. When that writer
	// lands, the reset must LIFT the restrictions it is entitled to clear before
	// deleting, or the sweep aborts on the first held activity. This entry is
	// that obligation, not a record of one already met.
	"activity activity_refuse_restricted_mutation": "a row-conditional statutory hold, not a protected store: preserving it would leave every activity behind on a reset meant to clear them, and no writer can set the restriction yet (#1557) — when one lands the reset must lift before it sweeps",
	// Not guards at all (migration 1787032690).
	"activity_link activity_link_last_activity_removed": "a clock-maintenance trigger, not a guard: it recomputes the last_activity_at of the records the deleted link reached and refuses no delete; the sweep deletes those records too, so the recompute is discarded with them",
	// The same shape one column over (migration 1787320000): the project clock
	// rather than the contact/company one. Recorded on its own line and not
	// folded into the entry above, because this map is keyed on the PAIR for the
	// reason its own comment gives — a table-keyed entry would ratify the next
	// DELETE trigger on activity_link sight unseen, including one that blocks.
	"activity_link activity_link_project_last_activity_removed": "a clock-maintenance trigger, not a guard: it recomputes project.last_activity_at for the project the deleted link filed the activity against and refuses no delete; `project` is not preserved, so the sweep deletes those rows too and the recompute is discarded with them",
	"capture_import capture_import_clocks":                      "a clock-maintenance trigger, not a guard: when a deleted import was on a thread its seat holds as personal it recomputes last_activity_at for the deals and companies the message reached and refuses no delete; `deal` and `company` are not preserved, so the sweep deletes those rows too and the recompute is discarded with them",
	"capture_thread_verdict capture_thread_verdict_clocks":      "a clock-maintenance trigger, not a guard: when a deleted verdict was a personal hold it recomputes last_activity_at for the deals and companies its thread reached and refuses no delete; `deal` and `company` are not preserved, so the sweep deletes those rows too and the recompute is discarded with them",
	"activity settlement_evidence_share":                        settlementEvidenceShare,
	"activity_participant settlement_evidence_share":            settlementEvidenceShare,
	"activity_link settlement_evidence_share":                   settlementEvidenceShare,
	"contact_email settlement_evidence_share":                   settlementEvidenceShare,

	"activity deleted_mail_clears_reply_settled":                    replySettledClear,
	"activity_participant deleted_participant_clears_reply_settled": replySettledClear,
	"contact_email deleted_contact_email_clears_reply_settled":      replySettledClear,

	"activity_link activity_link_strength_dates_removed":                   strengthDatesRecompute,
	"activity_participant activity_participant_strength_dates_removed":     strengthDatesRecompute,
	"contact_email contact_email_strength_dates_removed":                   strengthDatesRecompute,
	"capture_import capture_import_strength_dates_removed":                 strengthDatesRecompute,
	"capture_thread_verdict capture_thread_verdict_strength_dates_removed": strengthDatesRecompute,

	"relationship relationship_last_activity": "a clock-maintenance trigger, not a guard: it recomputes the employer's last_activity_at and refuses no delete",
	// Also not a guard (migration 1787226902): BEFORE DELETE ON company, it
	// sets deal.partner_company_id and deal.partner_attribution to NULL so a deleted
	// partner leaves no dangling attribution. It refuses no delete.
	//
	// It is not free, either, and "the deals go too" is not why it is safe.
	// resetTargetTables orders alphabetically and the sweep retries per pass, so
	// `deal` sorts before `offer` — whose deal_id is ON DELETE RESTRICT — and any
	// installation holding one offer defers `deal` to a later pass. `company`
	// is then deleted in that same pass with `deal` still fully populated, and the
	// trigger runs its UPDATE once per company row. The only index on the
	// column, idx_deal_partner, is partial on `archived_at IS NULL` while the
	// trigger's predicate carries no archived_at term, so the planner cannot use
	// it: each company costs a sequential scan of `deal`, repeated on every
	// deferred pass.
	//
	// It is safe because the work is discarded — `deal` is swept before the reset
	// commits either way — not because it never happens. A workspace with tens of
	// thousands of both pays O(companies x deals) inside the reset transaction, and
	// that is the cost this entry exists to put on the record.
	"company company_delete_clears_deal_partner": "a clear-the-reference trigger, not a guard: it nulls the partner attribution on deals that named the deleted company and refuses no delete. Not free — the sweep can defer `deal` behind `offer`'s ON DELETE RESTRICT, so this runs against a populated `deal` with a predicate idx_deal_partner cannot serve (it is partial on archived_at IS NULL), costing a scan per company; the rows are swept afterwards regardless, so the work is discarded rather than wrong",
})

func TestSweepTargetsCarryNoDeleteBlockingTrigger(t *testing.T) {
	t.Parallel()
	defer deleteGuardedSweepTargets.AssertAllMatched(t)
	e := integration.Setup(t)
	ctx := e.Admin()
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		targets, err := resetTargetTables(ctx, tx)
		if err != nil {
			return err
		}
		targetSet := make(map[string]bool, len(targets))
		for _, target := range targets {
			targetSet[target] = true
		}
		// tgtype bit 0x08 marks a trigger that fires on DELETE; tgisinternal
		// excludes FK-enforcement triggers so only real guards remain.
		rows, err := tx.Query(ctx, `
			SELECT c.relname, t.tgname
			FROM pg_trigger t
			JOIN pg_class c ON c.oid = t.tgrelid
			JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname = 'public'
			  AND NOT t.tgisinternal
			  AND (t.tgtype & 8) <> 0`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var table, trigger string
			if err := rows.Scan(&table, &trigger); err != nil {
				return err
			}
			if targetSet[table] && !deleteGuardedSweepTargets.Waived(t, table+" "+trigger) {
				t.Errorf("sweep target %q carries DELETE-firing trigger %q — an append-only or otherwise protected table belongs in preservedResetTables; a row-conditional guard belongs in deleteGuardedSweepTargets, with what the reset owes it", table, trigger)
			}
		}
		return rows.Err()
	}); err != nil {
		t.Fatalf("trigger scan: %v", err)
	}
}

// TestResetPurgesTheSealedCredentialsItsSweepOrphans: vault_secret carries no
// workspace_id — the tenant lives inside the ref and inside the AES-256-GCM
// AAD, deliberately, so it is operational infrastructure rather than a tenant
// table and the sweep never sees it.
//
// That means the sweep deletes the connection rows holding the refs and leaves
// the sealed ciphertext behind forever, unreachable but resident: credential
// material outliving the wipe that was supposed to produce a clean slate. The
// refs must therefore be collected BEFORE the rows go, and redeemed after.
//
// The assertion is that the secret is gone from the VAULT, not that a counter
// moved: an implementation that tallied refs without redeeming them would look
// identical from the evidence alone.
func TestResetPurgesTheSealedCredentialsItsSweepOrphans(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()

	vault := resetTestVault(t, e)
	wsID := ids.From[ids.WorkspaceKind](e.WS)
	seal := func(what string) string {
		t.Helper()
		ref, err := vault.Put(ctx, wsID, []byte(what))
		if err != nil {
			t.Fatalf("sealing %s: %v", what, err)
		}
		return string(ref)
	}

	// One per SPELLING, not one per table. The handle column is called
	// `credential_ref` on the connection tables, `vault_ref` on
	// extension_secret and `signing_secret_ref` on webhook_subscription — and
	// this test used to seed only the first, which is exactly why the
	// collection could be written against one name and look correct. A test
	// that exercises the spelling the code already knows about cannot fail on
	// the spellings it does not.
	mine := seal("a capture connection's oauth refresh token")
	extension := seal("an extension's api key")
	signing := seal("a webhook's signing secret")

	e.WsExec(t, `INSERT INTO capture_connection (id, user_id, provider, status, credential_ref)
		VALUES ($1, $2, 'gmail', 'connected', $3)`, ids.NewV7(), e.AdminUser, mine)
	e.WsExec(t, `INSERT INTO extension_secret (id, extension_name, key, vault_ref)
		VALUES ($1, 'openchannel', 'inbound', $2)`, ids.NewV7(), extension)
	e.WsExec(t, `INSERT INTO webhook_subscription (id, owner_id, target_url, event_types, signing_secret_ref)
		VALUES ($1, $2, 'https://example.test/hook', ARRAY['contact.created'], $3)`,
		ids.NewV7(), e.AdminUser, signing)

	h := dataResetHandlers{
		pool:             e.Pool,
		seeds:            deployconfig.Seeds{},
		dataResetAllowed: true,
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
		vault:            vault,
	}
	if _, err := h.run(ctx, "Authz"); err != nil {
		t.Fatalf("run: %v", err)
	}

	for _, c := range []struct{ what, ref string }{
		{"the capture connection's credential_ref", mine},
		{"the extension secret's vault_ref", extension},
		{"the webhook subscription's signing_secret_ref", signing},
	} {
		if _, err := vault.Get(ctx, wsID, keyvault.Ref(c.ref)); !errors.Is(err, keyvault.ErrNotFound) {
			t.Errorf("%s outlived the reset (Get returned %v) — a wipe that leaves credential material resident is not a clean slate", c.what, err)
		}
	}
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log
		WHERE action = 'reset_data' AND evidence->>'secrets_purged' = '3'`); got != 1 {
		t.Errorf("reset_data rows recording three purged secrets = %d, want 1", got)
	}
}

// resetTestVault builds the local vault provider over the harness pool. The
// root key is fixed and meaningless — these tests assert reachability of the
// ciphertext, never its contents.
func resetTestVault(t *testing.T, e *integration.Env) keyvault.Vault {
	t.Helper()
	vault, err := keyvault.New(keyvault.Config{
		RootKey: bytes.Repeat([]byte{7}, 32),
		Pool:    e.Pool,
	})
	if err != nil {
		t.Fatalf("building the test vault: %v", err)
	}
	return vault
}

// TestResetKeepsTheDeploymentCredentialsSealedBeforeIt: the mirror image of the
// purge above, and the half that is easy to lose.
//
// The relay password and the license token are sealed into the same vault, but
// their refs live in `setting` rather than in a `credential_ref` column, so the
// purge never collects them — which is correct, because those two must SURVIVE
// a reset. A reset returns the installation to first-boot state without
// re-creating it, and an installation that came back without its license would
// refuse to serve in production over a wipe that was supposed to be routine.
//
// Both halves have to agree: `vault_secret` is in preservedResetTables and both
// entries are marked AsInstallationIdentity. Dropping either marker leaves a ref
// pointing at nothing or a blob nobody names, and neither failure is visible
// until the next boot.
func TestResetKeepsTheDeploymentCredentialsSealedBeforeIt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()

	vault := resetTestVault(t, e)
	wsID := ids.From[ids.WorkspaceKind](e.WS)
	// Recorded as an earlier release's boot recorded it: the boot's own system
	// actor, through the settings store. No seeded role holds license:update,
	// so a human principal would prove nothing about the row the product wrote.
	sealed, err := vault.Put(ctx, wsID, []byte("a license token"))
	if err != nil {
		t.Fatalf("sealing the credential under test: %v", err)
	}
	if err := settings.Set(bootCtx(context.Background(), secretSealActor), NewSettingsStore(e.Pool), identity.LicenseTokenRef, string(sealed)); err != nil {
		t.Fatalf("recording the credential under test: %v", err)
	}
	ref, err := settings.Get(bootCtx(context.Background(), secretSealActor), NewSettingsStore(e.Pool), identity.LicenseTokenRef)
	if err != nil {
		t.Fatalf("reading the recorded ref: %v", err)
	}

	h := dataResetHandlers{
		pool:             e.Pool,
		seeds:            deployconfig.Seeds{},
		dataResetAllowed: true,
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
		vault:            vault,
	}
	if _, err := h.run(ctx, "Authz"); err != nil {
		t.Fatalf("run: %v", err)
	}

	after, err := settings.Get(bootCtx(context.Background(), secretSealActor), NewSettingsStore(e.Pool), identity.LicenseTokenRef)
	if err != nil {
		t.Fatalf("reading the ref after the reset: %v", err)
	}
	if after != ref {
		t.Fatalf("the reset left the license ref as %q, want the sealed ref — the next boot has no license", after)
	}
	if _, err := vault.Get(ctx, wsID, keyvault.Ref(ref)); err != nil {
		t.Errorf("the sealed license did not survive the reset (Get returned %v) — the ref survived but points at nothing", err)
	}
}

// An AI tool's connection survives a reset as its passport does. A kept
// passport holds a RESTRICT key onto its grant, so a swept grant stops the
// whole sweep.
func TestAResetKeepsAConnectedAITool(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO oauth_client (client_id, client_name, redirect_uris, created_via)
			VALUES ('reset-kept', 'Gemini', ARRAY['https://x.example/cb'], 'admin')`); err != nil {
			return err
		}
		var grantID ids.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO oauth_grant (client_id, user_id, scopes)
			VALUES ('reset-kept', $1, ARRAY['read']) RETURNING id`, e.AdminUser).Scan(&grantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO oauth_refresh_token (grant_id, token_hash, expires_at)
			VALUES ($1, encode(sha256('reset-refresh'), 'hex'), now() + interval '1 day')`, grantID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO passport (token_hash, granted_by, on_behalf_of, scopes, expires_at, oauth_grant_id)
			VALUES (encode(sha256('reset-passport'), 'hex'), $1, $1, ARRAY['read'], now() + interval '1 hour', $2)`, e.AdminUser, grantID); err != nil {
			return err
		}
		tables, err := resetTargetTables(ctx, tx)
		if err != nil {
			return err
		}
		return sweepWorkspaceData(ctx, tx, tables)
	})
	if err != nil {
		t.Fatalf("a reset with a connected AI tool: %v", err)
	}
	for table, query := range map[string]string{
		"oauth_client":        `SELECT count(*) FROM oauth_client WHERE client_id = 'reset-kept'`,
		"oauth_grant":         `SELECT count(*) FROM oauth_grant WHERE client_id = 'reset-kept'`,
		"oauth_refresh_token": `SELECT count(*) FROM oauth_refresh_token WHERE token_hash = encode(sha256('reset-refresh'), 'hex')`,
	} {
		if got := e.WsCount(t, query); got != 1 {
			t.Errorf("%s rows after a reset = %d, want the connection kept", table, got)
		}
	}
}

// A provider key and a connector app's secret are sealed settings too, and
// their rows survive a reset. Their blobs must survive with them: the purge
// reads every sealed setting's ref, or it deletes credentials the installation
// still names.
func TestResetKeepsTheSealedSettingsItsRowsStillName(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	vault := resetTestVault(t, e)
	sealing := WithVault(StoredConfig(e.Pool), vault, slog.New(slog.DiscardHandler))

	if err := config.Save(ctx, sealing, ai.GeminiKey, "a gemini key"); err != nil {
		t.Fatalf("saving the provider key: %v", err)
	}
	apps := capture.NewConnectorAppStore(NewSettingsStore(e.Pool), vault, nil)
	if err := apps.Set(ctx, capture.AppProviderGoogle, "1234-abc.apps.googleusercontent.com", "a client secret", ""); err != nil {
		t.Fatalf("saving the connector app: %v", err)
	}

	h := dataResetHandlers{
		pool:             e.Pool,
		seeds:            deployconfig.Seeds{},
		dataResetAllowed: true,
		log:              slog.New(slog.NewTextHandler(io.Discard, nil)),
		vault:            vault,
	}
	if _, err := h.run(ctx, "Authz"); err != nil {
		t.Fatalf("run: %v", err)
	}

	if key, err := config.StoredVal(ctx, sealing, ai.GeminiKey); err != nil || key != "a gemini key" {
		t.Errorf("the provider key reads %q %v after the reset, want the sealed key", key, err)
	}
	app, held, err := apps.Credentials(ctx, capture.AppProviderGoogle)
	if err != nil || !held || app.ClientSecretRef != "a client secret" {
		t.Errorf("the connector app reads held=%v %v after the reset, want its sealed secret", held, err)
	}
	if n := e.WsCount(t, `SELECT count(*) FROM vault_secret`); n != 2 {
		t.Errorf("%d sealed blobs after the reset, want the 2 the rows still name", n)
	}
}

// A reset clears a company's fact counter with the company. A trigger writes
// the counter on every fact delete the sweep makes. A counter left behind
// would point at nothing and outlive the reset.
func TestAResetLeavesNoFactRevision(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	ctx := e.Admin()
	company := mergeTestCompany(t, e, "Reset Lookup GmbH")
	applyUndoLookup(t, e, company, undoObservation("mail_provider", "mail", "Mail"))
	if got := e.WsCount(t, "SELECT count(*) FROM company_fact_revision"); got == 0 {
		t.Fatal("the lookup left no fact revision to clear; the fixture proves nothing")
	}
	err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		tables, err := resetTargetTables(ctx, tx)
		if err != nil {
			return err
		}
		return sweepWorkspaceData(ctx, tx, tables)
	})
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if got := e.WsCount(t, "SELECT count(*) FROM company_fact_revision"); got != 0 {
		t.Fatalf("a reset left %d fact revision rows behind", got)
	}
}

// A reset clears a refused send and the decision to send it anyway. What it
// keeps is the audit row: who decided, when, and under which reason.
func TestAResetClearsADirectedSendAndKeepsItsAuditRow(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	conn := integration.OwnerConn(t)
	var review ids.UUID
	if err := conn.QueryRow(context.Background(), `
		INSERT INTO communication_review (state, reason_code, refusals, initiated_by)
		VALUES ('needs_repair', 'no_marketing_consent',
		        '[{"address": "anna@example.test", "reason_code": "no_marketing_consent"}]', $1)
		RETURNING id`, e.Rep1).Scan(&review); err != nil {
		t.Fatalf("seeding the refused send: %v", err)
	}
	director := e.As(e.Rep1, []ids.UUID{e.Team1}, principal.Permissions{
		RoleKeys: []string{"admin"},
		Objects: map[string]principal.ObjectGrant{
			"contact":                 {Read: true, Update: true},
			"communication_exception": {Create: true, Read: true, Update: true, Delete: true},
		},
	})
	instruction, err := consent.NewStore(e.DB()).DirectSend(director, review, consent.DirectInput{
		ReasonCode:     consent.ReasonContractualNecessity,
		Explanation:    "The framework agreement obliges us to send this notice.",
		WarningVersion: consent.OverrideWarningVersion,
		Acknowledged:   true,
	})
	if err != nil {
		t.Fatalf("directing the send: %v", err)
	}
	if _, err := conn.Exec(context.Background(), `DELETE FROM communication_instruction WHERE id = $1`, instruction.ID); err == nil {
		t.Fatal("a direct delete removed a decision whose review still stands")
	}

	ctx := e.Admin()
	err = database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		tables, err := resetTargetTables(ctx, tx)
		if err != nil {
			return err
		}
		return sweepWorkspaceData(ctx, tx, tables)
	})
	if err != nil {
		t.Fatalf("a reset with a directed send in the data: %v", err)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM communication_review`) + e.WsCount(t, `SELECT count(*) FROM communication_instruction`); got != 0 {
		t.Errorf("the reset left %d review and instruction rows", got)
	}
	if got := e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'communication_instruction'
		AND entity_id = $1 AND action = 'create' AND after ->> 'reason_code' = $2`, instruction.ID, consent.ReasonContractualNecessity); got != 1 {
		t.Errorf("%d audit rows record the decision after the reset, want 1", got)
	}
}
