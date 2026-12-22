// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// GET /home/done ("Done for you") and the System issues of GET /home/deals,
// read through the attention service from a real database.

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/compose/magic"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func doneService(t *testing.T, e *integration.Env) *attention.Service {
	return compose.NewAttentionService(e.Pool, approvals.NewService(e.DB()), func() time.Time { return clocktest.Now(t) })
}

func homeDoneFor(t *testing.T, e *integration.Env, perms principal.Permissions) crmcontracts.HomeDone {
	t.Helper()
	out, err := doneService(t, e).HomeDone(e.As(e.Rep1, []ids.UUID{e.Team1}, perms))
	if err != nil {
		t.Fatalf("reading Done for you: %v", err)
	}
	return out
}

// dealFixture is the pipeline and open stage the deals of one test sit in.
type dealFixture struct {
	pipeline ids.PipelineID
	open     ids.StageID
}

func newDealFixture(t *testing.T, e *integration.Env) dealFixture {
	t.Helper()
	pipeline, open, _ := integration.DealFixture(t, e)
	return dealFixture{pipeline, open}
}

// seedChangedDeal makes an open deal of owner with one change Margince made.
// The change is to its amount, as the nightly pass leaves it: an audit row and the correction naming it.
func seedChangedDeal(t *testing.T, e *integration.Env, f dealFixture, name string, owner ids.UUID, amountMinor int64) ids.UUID {
	t.Helper()
	pipeline, open := f.pipeline, f.open
	id, audit := ids.NewV7(), ids.NewV7()
	e.WsExec(t, `INSERT INTO deal (id, name, pipeline_id, stage_id, owner_id, amount_minor, currency, source, captured_by)
		VALUES ($1, $2, $3, $4, $5, $6, 'EUR', 'manual', 'human:x')`, id, name, pipeline, open, owner, amountMinor)
	e.WsExec(t, `INSERT INTO audit_log (id, actor_type, actor_id, action, entity_type, entity_id, occurred_at)
		VALUES ($1::uuid, 'agent', 'agent:job-' || $1::text, 'advance_stage', 'deal', $2, now())`, audit, id)
	e.WsExec(t, `INSERT INTO deal_correction (deal_id, audit_log_id, correction, fields, remaining_open_stages, asking, standing_close_date, captured_by)
		VALUES ($1, $2, $3, ARRAY['stage_id'], '1', '1', '2026-01-01', 'agent:x')`, id, audit, deals.VerdictStageMoveCorrection)
	return id
}

// seedMaintenance makes a machine change on a deal of owner that no correction names.
// Each change has its own actor, so no two fold into one line.
func seedMaintenance(t *testing.T, e *integration.Env, f dealFixture, owner ids.UUID) {
	t.Helper()
	pipeline, open := f.pipeline, f.open
	id := e.SeedDeal(t, "Maintained "+ids.NewV7().String(), pipeline, open, &owner)
	e.WsExec(t, `INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, occurred_at)
		VALUES ('agent', 'agent:job-' || $1::text, 'advance_stage', 'deal', $1::uuid, now())`, id)
}

func doneDealIDs(out crmcontracts.HomeDone) []ids.UUID {
	var got []ids.UUID
	for _, d := range out.Deals {
		got = append(got, ids.UUID(d.DealId))
	}
	return got
}

func TestHomeDoneNamesAndCountsNothingOfAnotherSellersDeal(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	mine := seedChangedDeal(t, e, f, "Mine to review", e.Rep1, 100_000)
	seedChangedDeal(t, e, f, "Colleague secret deal", e.Rep3, 900_000)
	seedMaintenance(t, e, f, e.Rep2)
	teammate := seedChangedDeal(t, e, f, "Teammate deal", e.Rep2, 500_000)
	e.WsExec(t, `UPDATE deal SET status='lost',closed_at=now(),lost_reason='price',fx_rate_to_base=1 WHERE id=$1`, teammate)

	// The widest row scope there is: only the owner and works-on filters can leave the deal out.
	out := homeDoneFor(t, e, allRowsPerms())

	if got := doneDealIDs(out); len(got) != 1 || got[0] != mine {
		t.Fatalf("deals = %v, want only the reader's own deal %s", got, mine)
	}
	if out.OtherDealChanges != nil {
		t.Fatalf("another owner in Home receipts: %v", *out.OtherDealChanges)
	}
	if out.DealsTotal != 1 {
		t.Errorf("deals_total = %d, want 1: a colleague's deal is not counted", out.DealsTotal)
	}
	if out.Maintenance.Count != 0 {
		t.Errorf("maintenance = %d, want 0: the colleague's change is not the reader's to count", out.Maintenance.Count)
	}
	wire, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(wire), "Colleague secret deal") {
		t.Errorf("the answer names a colleague's deal: %s", wire)
	}
}

func TestHomeDoneLeavesOutAnAmountTheMaskWithholds(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	seedChangedDeal(t, e, f, "Priced", e.Rep1, 250_000)

	if open := homeDoneFor(t, e, integration.AccountRepPerms); len(open.Deals) != 1 || open.Deals[0].ValueBaseMinor == nil {
		t.Fatalf("an unmasked reader got %+v, want the deal with its value", open.Deals)
	}
	masked := integration.AccountRepPerms
	masked.Objects = maps.Clone(masked.Objects)
	masked.FieldMasks = []principal.FieldMask{
		{Object: "deal", Field: "amount_minor", Condition: principal.MaskAlways},
		{Object: "deal", Field: "currency", Condition: principal.MaskAlways},
	}
	out := homeDoneFor(t, e, masked)
	if len(out.Deals) != 1 {
		t.Fatalf("a masked reader got %d deals, want the deal without its value", len(out.Deals))
	}
	if out.Deals[0].ValueBaseMinor != nil {
		t.Errorf("a masked amount reached the reader: %d", *out.Deals[0].ValueBaseMinor)
	}
}

func TestHomeDoneListsDealsFirstLargestFirstAndCountsTheRestOnce(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	small := seedChangedDeal(t, e, f, "Small", e.Rep1, 10_000)
	large := seedChangedDeal(t, e, f, "Large", e.Rep1, 900_000)
	for range 3 {
		seedMaintenance(t, e, f, e.Rep1)
	}

	out := homeDoneFor(t, e, allRowsPerms())
	if got := doneDealIDs(out); len(got) != 2 || got[0] != large || got[1] != small {
		t.Fatalf("deals = %v, want the largest value first: %s then %s", got, large, small)
	}
	if out.Maintenance.Count == 0 {
		t.Fatal("maintenance = 0, want the changes that are on no deal entry counted")
	}
	// Every completed change is on a deal or in the count, once: the old receipt read
	// holds the same population.
	handled, err := doneService(t, e).HandledForYou(e.As(e.Rep1, []ids.UUID{e.Team1}, allRowsPerms()), nil)
	if err != nil {
		t.Fatal(err)
	}
	onDeals := 0
	for _, d := range out.Deals {
		onDeals += len(d.Receipts)
		if len(d.Receipts) != 1 || d.Unloaded != 0 {
			t.Errorf("deal %s has %d receipts and %d unloaded, want its one change drawn", d.DealName, len(d.Receipts), d.Unloaded)
		}
	}
	if onDeals+out.Maintenance.Count != len(handled.Receipts) {
		t.Errorf("%d on deals + %d maintenance, but the old read lists %d receipts", onDeals, out.Maintenance.Count, len(handled.Receipts))
	}
}

func TestHomeDoneCountsMailTheReaderMayReadAndNotMailHeldBack(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	contact := e.SeedContact(t, "Ana Mine", &e.Rep1)
	savedMail := func(audience string) {
		id := ids.NewV7()
		e.WsExec(t, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by, audience)
			VALUES ($1, 'email', 'Offer', now(), 'connector:gmail', 'connector:gmail', $2)`, id, audience)
		e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1, 'contact', $2)`, id, contact)
		e.WsExec(t, `INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, occurred_at)
			VALUES ('connector', 'connector:gmail', 'create', 'activity', $1, now())`, id)
	}
	savedMail("workspace")
	if got := homeDoneFor(t, e, allRowsPerms()).Maintenance.Count; got != 1 {
		t.Fatalf("maintenance = %d with one readable mail, want 1", got)
	}
	savedMail("participants")
	if got := homeDoneFor(t, e, allRowsPerms()).Maintenance.Count; got != 1 {
		t.Errorf("maintenance = %d, want 1: a mail kept to its participants is not counted for the reader", got)
	}
}

type failingChanges struct{}

func (failingChanges) PendingChangesOnOpenDeals(context.Context, *time.Time) (deals.ChangeSummary, error) {
	return deals.ChangeSummary{}, errors.New("the corrections could not be read")
}

func TestHomeDoneNamesASourceThatFailedAndKeepsTheOtherPart(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	seedMaintenance(t, e, f, e.Rep1)
	seedChangedDeal(t, e, f, "Changed", e.Rep1, 5_000)
	svc := doneService(t, e).WithHomeChanges(failingChanges{})

	out, err := svc.HomeDone(e.As(e.Rep1, []ids.UUID{e.Team1}, allRowsPerms()))
	if err != nil {
		t.Fatalf("a failed deal source failed the whole read: %v", err)
	}
	failed := false
	for _, missing := range out.SourcesUnavailable {
		failed = failed || (missing.Source == "deal_changes" && missing.Reason == crmcontracts.WorklistSourceUnavailableReasonFailed)
	}
	if !failed {
		t.Errorf("sources_unavailable = %+v, want the deal changes named as failed", out.SourcesUnavailable)
	}
	if out.Deals == nil || len(out.Deals) != 0 {
		t.Errorf("deals = %v, want an empty list beside the named failure", out.Deals)
	}
	// The changed deal's receipt cannot be placed on a deal, so it counts here. That count is a floor.
	if out.Maintenance.Count != 2 || !out.Maintenance.IsFloor {
		t.Errorf("maintenance = %+v, want 2 and a floor: the deal changes did not answer", out.Maintenance)
	}
}

// A reader missing the grant of one record type gets that source named as withheld,
// and a maintenance count that is a floor.
func TestHomeDoneMakesTheMaintenanceCountAFloorWhenASourceIsWithheld(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	seedMaintenance(t, e, f, e.Rep1)
	perms := allRowsPerms()
	perms.Objects = maps.Clone(perms.Objects)
	delete(perms.Objects, "company")

	out := homeDoneFor(t, e, perms)
	withheld := false
	for _, missing := range out.SourcesUnavailable {
		withheld = withheld || missing.Reason == crmcontracts.WorklistSourceUnavailableReasonWithheld
	}
	if !withheld {
		t.Fatalf("sources_unavailable = %+v, want a withheld source for the missing company grant", out.SourcesUnavailable)
	}
	if !out.Maintenance.IsFloor {
		t.Errorf("maintenance = %+v, want a floor: a source was withheld", out.Maintenance)
	}
}

func TestHomeDoneStatementsDoNotGrowWithTheNumberOfDeals(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	read := func() database.StatementCost {
		ctx, meter := database.WithStatementMeter(e.As(e.Rep1, []ids.UUID{e.Team1}, allRowsPerms()))
		if _, err := doneService(t, e).HomeDone(ctx); err != nil {
			t.Fatal(err)
		}
		return meter.Cost()
	}
	seedChangedDeal(t, e, f, "First", e.Rep1, 1_000)
	seedMaintenance(t, e, f, e.Rep1)
	few := read()
	for i := range 12 {
		seedChangedDeal(t, e, f, "More "+string(rune('A'+i)), e.Rep1, int64(2_000+i))
		seedMaintenance(t, e, f, e.Rep1)
	}
	many := read()
	t.Logf("1 deal: %d statements, %d acquires; 13 deals: %d statements, %d acquires", few.Statements, few.Acquires, many.Statements, many.Acquires)
	if many.Statements > few.Statements || many.Acquires > few.Acquires {
		t.Errorf("13 deals cost %d statements on %d acquires, 1 deal cost %d on %d: the cost grows with the deals",
			many.Statements, many.Acquires, few.Statements, few.Acquires)
	}
}

// seedFailedAIRun leaves one failed AI run of the reader, a System health row of the day.
func seedFailedAIRun(t *testing.T, e *integration.Env, kind string) {
	t.Helper()
	e.WsExec(t, `INSERT INTO ai_task_run (source, occurrence_key, kind, actor_scope, actor_user_id, state, queued_at, started_at, finished_at)
		VALUES ('test', $1, $2, 'personal', $3, 'failed', now(), now(), now())`, ids.NewV7().String(), kind, e.Rep1)
}

func systemPerms(withRight bool) principal.Permissions {
	perms := allRowsPerms()
	perms.Objects = maps.Clone(perms.Objects)
	if withRight {
		perms.Objects["job_health"] = principal.ObjectGrant{Read: true}
	}
	return perms
}

func TestSystemIssuesCountEqualsTheListAndWorkspaceRowsNeedTheRight(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seedFailedAIRun(t, e, "site_triage")
	seedFailedAIRun(t, e, "signal_extract")

	entitled := homeDealsFor(t, e, systemPerms(true))
	if !entitled.System.Visible {
		t.Fatal("a reader with job_health read does not get the System tab")
	}
	if entitled.Counts.SystemIssues != 2 || entitled.Counts.SystemIssues != len(entitled.System.Issues) {
		t.Fatalf("count %d, list %d: want the two failed runs in both, so the same number", entitled.Counts.SystemIssues, len(entitled.System.Issues))
	}
	for _, issue := range entitled.System.Issues {
		if issue.Kind != crmcontracts.HomeSystemIssueKindAiWork || issue.Fix.Screen != crmcontracts.HomeSystemFixScreenAiActivity {
			t.Errorf("issue %+v, want an AI work issue fixed on the AI activity screen", issue)
		}
	}

	narrow := homeDealsFor(t, e, systemPerms(false))
	if len(narrow.System.Issues) != 0 || narrow.Counts.SystemIssues != 0 {
		t.Errorf("a reader without the right got %d issues, count %d, want no workspace-wide rows",
			len(narrow.System.Issues), narrow.Counts.SystemIssues)
	}
}

func TestHomeDoneKeepsTheOwnersArchiveReceipt(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	id := e.SeedDeal(t, "Archived deal", f.pipeline, f.open, &e.Rep1)
	e.WsExec(t, `UPDATE deal SET archived_at=now() WHERE id=$1`, id)
	e.WsExec(t, `INSERT INTO audit_log (actor_type, actor_id, action, entity_type, entity_id, occurred_at)
		VALUES ('agent', 'agent:job-' || $1::text, 'archive', 'deal', $1::uuid, now())`, id)
	out := homeDoneFor(t, e, allRowsPerms())
	if out.OtherDealChanges == nil || len(*out.OtherDealChanges) != 1 {
		t.Fatalf("expected the owner's archive receipt, got %v", out.OtherDealChanges)
	}
}

func TestHomeDoneLeavesOutADealClosedAsLost(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	open := seedChangedDeal(t, e, f, "Still open", e.Rep1, 100_000)
	lost := seedChangedDeal(t, e, f, "Closed as lost", e.Rep1, 900_000)
	e.WsExec(t, `UPDATE deal SET status = 'lost', closed_at = now(), lost_reason = 'price', fx_rate_to_base = 1 WHERE id = $1`, lost)

	out := homeDoneFor(t, e, allRowsPerms())
	if got := doneDealIDs(out); len(got) != 1 || got[0] != open || out.DealsTotal != 1 {
		t.Fatalf("deals = %v (total %d), want only the open deal %s", got, out.DealsTotal, open)
	}
}

// The index that keeps Done for you cheap holds the rows of the actors the
// read asks for. An actor added to the read and not to the index makes every
// read walk the whole window again. No failing result would show it.
func TestTheMachineChangeIndexHoldsTheActorsDoneForYouReads(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	definition := e.WsScalar(t, `SELECT indexdef FROM pg_indexes WHERE indexname = 'idx_audit_machine_changes'`)
	if definition == "" {
		t.Fatal("the partial index on machine changes is missing")
	}
	for _, actor := range magic.MachineActors() {
		if !strings.Contains(definition, "'"+actor+"'") {
			t.Errorf("the index does not hold %q rows, which the read asks for: %s", actor, definition)
		}
	}
}

// The old Done for you read the completed changes twice: GET /worklist/handled and
// the done lane of GET /magic each ran the same audit_log reads. The one read
// costs less than the two, which is what the count here holds.
func TestHomeDoneCostsLessThanTheTwoReadsItReplaces(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	f := newDealFixture(t, e)
	seedChangedDeal(t, e, f, "Changed", e.Rep1, 5_000)
	seedMaintenance(t, e, f, e.Rep1)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, allRowsPerms())
	meter := func(read func(context.Context) error) database.StatementCost {
		metered, m := database.WithStatementMeter(ctx)
		if err := read(metered); err != nil {
			t.Fatal(err)
		}
		return m.Cost()
	}
	svc := doneService(t, e)
	handled := meter(func(ctx context.Context) error { _, err := svc.HandledForYou(ctx, nil); return err })
	lane := meter(func(ctx context.Context) error {
		_, err := magic.NewService(e.Pool, nil, func() time.Time { return clocktest.Now(t) }).Read(ctx, nil, 100)
		return err
	})
	one := meter(func(ctx context.Context) error { _, err := svc.HomeDone(ctx); return err })
	t.Logf("old receipts read: %d statements; old magic read: %d; one read: %d", handled.Statements, lane.Statements, one.Statements)
	if one.Statements >= handled.Statements+lane.Statements {
		t.Errorf("the one read costs %d statements, the two it replaces %d together", one.Statements, handled.Statements+lane.Statements)
	}
}
