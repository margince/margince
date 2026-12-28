// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealreads

// Deal health (B-E09.15/.16/.17, formulas-and-rules §10.5) over real
// rows: fixed seed + fixed clock reproduces the spec's worked example;
// the score is advisory — computing it mutates nothing; a §8-stalled
// deal reads at-risk with its commitments factor zeroed.

import (
	"context"
	"maps"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// healthClock is the fixed evaluation instant every seeded timestamp is
// pinned relative to.
var healthClock = time.Date(2026, 6, 4, 12, 0, 0, 0, time.UTC)

// seedHealthyDeal builds the §10.5 worked-example fixture: last
// activity 5 days ago (recency 0.8), 16.8 days in stage against the
// 14-day fallback (1.2× → velocity 0.6), two two-way-engaged
// stakeholders plus a one-way broadcast target (engagement 2/3), one
// open task due in the future (commitments 1.0, not stalled).
func seedHealthyDeal(t *testing.T, e *recordfixture.Env, owner *pgx.Conn) (deal ids.UUID, engaged []ids.UUID, freshest ids.UUID) {
	t.Helper()
	ctx := context.Background()
	pipeline, open, _ := recordfixture.DealFixture(t, e)

	d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Name: "Worked Example", PipelineID: pipeline, StageID: open, Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	deal = ids.UUID(d.Id)
	if _, err := owner.Exec(ctx,
		`UPDATE deal SET last_activity_at = $2 WHERE id = $1`,
		deal, healthClock.AddDate(0, 0, -5)); err != nil {
		t.Fatal(err)
	}
	// CreateDeal wrote the initial stage-entry history row at wall time;
	// pin it so days-in-stage is exactly 1.2× the 14-day fallback.
	if _, err := owner.Exec(ctx,
		`UPDATE deal_stage_history SET changed_at = $2 WHERE deal_id = $1`,
		deal, healthClock.Add(-time.Duration(1.2*14*24*float64(time.Hour)))); err != nil {
		t.Fatal(err)
	}

	// The recency evidence record: the freshest live activity on the deal.
	freshest = testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'call', 'checkpoint', '2026-05-30T12:00:00Z', 'manual', 'human:x')`)
	recordfixture.LinkActivity(t, owner, freshest, "deal", deal)

	// Two stakeholders with BOTH directions inside the 90-day window →
	// engaged; a third who only ever received our outbound → not.
	for range 2 {
		engaged = append(engaged, recordfixture.SeedStakeholder(t, e, owner, deal, "inbound", "outbound"))
	}
	recordfixture.SeedStakeholder(t, e, owner, deal, "outbound", "outbound")

	// An open task due AFTER the clock: a commitment, but not overdue.
	// Logged BEFORE the checkpoint call so the call stays the deal's
	// freshest activity — the recency evidence the test pins.
	pending := testworkspace.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, source, captured_by)
		VALUES ($1, 'task', 'send proposal', '2026-05-25T12:00:00Z', '2026-06-08T12:00:00Z', 'manual', 'human:x')`)
	recordfixture.LinkActivity(t, owner, pending, "deal", deal)
	return deal, engaged, freshest
}

func TestDealHealthReproducesTheWorkedExampleOverSeededRows(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	deal, engaged, freshest := seedHealthyDeal(t, e, owner)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AdminPerms)

	got, err := e.Deals.DealHealth(ctx, ids.From[ids.DealKind](deal), healthClock)
	if err != nil {
		t.Fatal(err)
	}
	want := deals.DealHealthFactors{ActivityRecency: 0.8, StageVelocity: 0.6, Engagement: 2.0 / 3.0, Commitments: 1.0}
	if got.Factors != want {
		t.Fatalf("factors = %+v, want %+v", got.Factors, want)
	}
	wantHealth := 0.30*0.8 + 0.25*0.6 + 0.20*(2.0/3.0) + 0.25*1.0
	if math.Abs(got.Health-wantHealth) > 1e-9 {
		t.Fatalf("health = %.12f, want %.12f", got.Health, wantHealth)
	}
	if got.AtRisk {
		t.Fatalf("worked example is healthy, not at risk (%.3f)", got.Health)
	}

	// The evidence names the exact source records (B-E09.16).
	if got.Evidence.MostRecentActivityID == nil || *got.Evidence.MostRecentActivityID != freshest {
		t.Fatalf("recency evidence = %v, want the freshest deal activity %s", got.Evidence.MostRecentActivityID, freshest)
	}
	if len(got.Evidence.EngagedStakeholderIDs) != 2 {
		t.Fatalf("engaged stakeholders = %v, want exactly the two two-way contacts", got.Evidence.EngagedStakeholderIDs)
	}
	seen := map[ids.UUID]bool{}
	for _, id := range got.Evidence.EngagedStakeholderIDs {
		seen[id] = true
	}
	for _, id := range engaged {
		if !seen[id] {
			t.Fatalf("engaged evidence %v misses two-way stakeholder %s", got.Evidence.EngagedStakeholderIDs, id)
		}
	}
	if len(got.Evidence.OverdueTaskIDs) != 0 {
		t.Fatalf("a task due in the future is not overdue: %v", got.Evidence.OverdueTaskIDs)
	}
	if got.Evidence.ExpectedDaysInStage != 14 {
		t.Fatalf("expected days = %f, want the 14-day fallback (no won-deal history)", got.Evidence.ExpectedDaysInStage)
	}

	// Determinism: the same seed + clock reproduces the same score.
	again, err := e.Deals.DealHealth(ctx, ids.From[ids.DealKind](deal), healthClock)
	if err != nil {
		t.Fatal(err)
	}
	if again.Health != got.Health || again.Factors != got.Factors {
		t.Fatalf("same seed + clock → %.12f then %.12f", got.Health, again.Health)
	}
}

// The B-E09.17 advisory guard: computing health writes NOTHING — the
// deal row (stage, status, version, every column) is byte-identical
// after the computation.
func TestDealHealthComputationNeverMutatesTheDeal(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	deal, _, _ := seedHealthyDeal(t, e, owner)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AdminPerms)

	snapshot := func() string {
		var row string
		if err := owner.QueryRow(context.Background(),
			`SELECT to_jsonb(d)::text FROM deal d WHERE id = $1`, deal).Scan(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	before := snapshot()
	if _, err := e.Deals.DealHealth(ctx, ids.From[ids.DealKind](deal), healthClock); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(); after != before {
		t.Fatalf("computing health mutated the deal row:\nbefore: %s\nafter:  %s", before, after)
	}
}

// A §8-stalled deal reads at-risk: recency and velocity floored by the
// idle time, commitments zeroed by the stalled flag even though the
// overdue task still shows in the evidence.
func TestStalledDealReadsAtRisk(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	ctx := e.As(e.Rep1, []ids.UUID{e.Team1}, testworkspace.AdminPerms)

	d, err := e.Deals.CreateDeal(e.Admin(), deals.CreateDealInput{
		Name: "Gone Quiet", PipelineID: pipeline, StageID: open, Source: "manual",
	})
	if err != nil {
		t.Fatal(err)
	}
	deal := ids.UUID(d.Id)
	idleSince := healthClock.AddDate(0, 0, -90)
	if _, err := owner.Exec(context.Background(),
		`UPDATE deal_stage_history SET changed_at = $2 WHERE deal_id = $1`, deal, idleSince); err != nil {
		t.Fatal(err)
	}
	// The last word on the deal is a call 90 days back. The overdue task filed
	// after it is no contact, so the deal stays idle since the call.
	onDeal := []activities.ActivityLinkInput{{EntityType: "deal", EntityID: deal}}
	callSubject, taskSubject := "last call", "never followed up"
	taskAt, dueAt := time.Date(2026, 3, 6, 12, 0, 0, 0, time.UTC), time.Date(2026, 3, 20, 12, 0, 0, 0, time.UTC)
	if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "call", Subject: &callSubject, OccurredAt: &idleSince, Source: "manual", Links: onDeal,
	}); err != nil {
		t.Fatal(err)
	}
	task, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
		Kind: "task", Subject: &taskSubject, OccurredAt: &taskAt, DueAt: &dueAt, Source: "manual", Links: onDeal,
	})
	if err != nil {
		t.Fatal(err)
	}
	overdue := ids.UUID(task.Id)

	got, err := e.Deals.DealHealth(ctx, ids.From[ids.DealKind](deal), healthClock)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Evidence.Stalled {
		t.Fatal("90 idle days must read as stalled (§8)")
	}
	if got.Factors.Commitments != 0.0 {
		t.Fatalf("stalled deal commitments = %f, want 0.0 regardless of overdue count", got.Factors.Commitments)
	}
	if len(got.Evidence.OverdueTaskIDs) != 1 || got.Evidence.OverdueTaskIDs[0] != overdue {
		t.Fatalf("overdue evidence = %v, want [%s]", got.Evidence.OverdueTaskIDs, overdue)
	}
	if !got.AtRisk || got.Health >= 0.35 {
		t.Fatalf("stalled+silent deal → health %.3f (at_risk=%v), want < 0.35 and at_risk", got.Health, got.AtRisk)
	}
}

// An imported win lands its whole history in one instant, so its stint in a
// stage reads as zero days. It does not set the pace the stage-velocity
// factor compares against. Ten wins saved before provenance was kept, four days
// in the stage, set it to four, however many imported wins sit beside them.
func TestImportedWinsDoNotSetTheStagePace(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	pipeline, open, won := recordfixture.DealFixture(t, e)
	seedFourDayWins(t, e, owner, pipeline, open, won)
	run := testworkspace.SeedIDRow(t, owner, healthImportRunSQL)
	objects := maps.Clone(testworkspace.AdminPerms.Objects)
	objects["import_run"] = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}
	importer := e.As(e.AdminUser, nil, principal.Permissions{RoleKeys: testworkspace.AdminPerms.RoleKeys, Objects: objects, RowScope: principal.RowScopeAll})
	importer = storekit.WithImportRun(storekit.WithBatch(importer, run), run)
	closed := clocktest.Now(t)
	for range 11 {
		if err := e.Deals.Tx(importer, func(tx pgx.Tx) error {
			_, err := e.Deals.ImportDealTx(importer, tx, deals.CreateDealInput{Name: "Imported win", PipelineID: pipeline, Source: "import"},
				&deals.ImportTerminal{StageID: won, ClosedAt: &closed}, deals.CustomColumns{})
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}

	if days := expectedDaysIn(t, e, pipeline, open); math.Abs(days-4) > 0.01 {
		t.Fatalf("expected days = %f, want the four days of the wins moved here, not the imported ones", days)
	}
}

// Two moves can share an instant. The one written first ends the stint before
// them, whatever their ids say. Here that is an imported move. So each one-day
// stint ending in such a pair is left out, and the four-day pace holds.
func TestAStintEndsAtTheMoveWrittenFirstInItsInstant(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	ctx := context.Background()
	pipeline, open, won := recordfixture.DealFixture(t, e)
	seedFourDayWins(t, e, owner, pipeline, open, won)
	run := testworkspace.SeedIDRow(t, owner, healthImportRunSQL)
	reason := "purchase_order"
	for range 11 {
		d := e.SeedDeal(t, "Won in one instant", pipeline, open, nil)
		if _, err := e.Deals.AdvanceDeal(e.Admin(), ids.From[ids.DealKind](d), deals.AdvanceDealInput{ToStageID: won, WonWithoutContractReason: &reason}); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, `DELETE FROM deal_stage_history WHERE deal_id = $1`, d); err != nil {
			t.Fatal(err)
		}
		left := clocktest.Now(t).Add(-time.Hour)
		earlierID, laterID := ids.NewV7(), ids.NewV7()
		if earlierID.String() > laterID.String() {
			earlierID, laterID = laterID, earlierID
		}
		for _, move := range []struct {
			id         ids.UUID
			stage      ids.StageID
			at         time.Time
			provenance string
			run        *ids.UUID
		}{
			{ids.NewV7(), open, left.Add(-24 * time.Hour), "recorded", nil},
			{laterID, won, left, "imported", &run},
			{earlierID, won, left, "recorded", nil},
		} {
			if _, err := owner.Exec(ctx, `INSERT INTO deal_stage_history (id, deal_id, to_stage_id, changed_by, changed_at, provenance, import_run_id)
				VALUES ($1, $2, $3, 'human:x', $4, $5, $6)`, move.id, d, move.stage, move.at, move.provenance, move.run); err != nil {
				t.Fatal(err)
			}
		}
	}
	if days := expectedDaysIn(t, e, pipeline, open); math.Abs(days-4) > 0.01 {
		t.Fatalf("expected days = %f, want four: a one-day stint that ends at an imported move does not count", days)
	}
}

const healthImportRunSQL = `INSERT INTO import_run (id, connector, status, source_ref, captured_by)
	VALUES ($1, 'csv', 'running', 'deals.csv', 'human:test')`

// seedFourDayWins wins ten deals that spent four days in the open stage, with
// moves saved before provenance was kept.
func seedFourDayWins(t *testing.T, e *recordfixture.Env, owner *pgx.Conn, pipeline ids.PipelineID, open, won ids.StageID) {
	t.Helper()
	reason := "purchase_order"
	for range 10 {
		d := e.SeedDeal(t, "Won here", pipeline, open, nil)
		if _, err := e.Deals.AdvanceDeal(e.Admin(), ids.From[ids.DealKind](d), deals.AdvanceDealInput{ToStageID: won, WonWithoutContractReason: &reason}); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(context.Background(), `UPDATE deal_stage_history SET provenance = NULL,
			changed_at = changed_at - CASE WHEN from_stage_id IS NULL THEN interval '4 days' ELSE interval '0' END
			WHERE deal_id = $1`, d); err != nil {
			t.Fatal(err)
		}
	}
}

// expectedDaysIn is the pace a fresh deal in stage is measured against.
func expectedDaysIn(t *testing.T, e *recordfixture.Env, pipeline ids.PipelineID, stage ids.StageID) float64 {
	t.Helper()
	subject := e.SeedDeal(t, "Paced", pipeline, stage, nil)
	got, err := e.Deals.DealHealth(e.Admin(), ids.From[ids.DealKind](subject), clocktest.Now(t))
	if err != nil {
		t.Fatal(err)
	}
	return got.Evidence.ExpectedDaysInStage
}

func TestStageMedianNeedsTenRecentWins(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	owner := testworkspace.OwnerConn(t)
	pipeline, open, won := recordfixture.DealFixture(t, e)
	subject := ids.From[ids.DealKind](e.SeedDeal(t, "Paced", pipeline, open, nil))
	read := func() *float64 {
		row, err := e.Deals.GetDeal(e.Admin(), subject, storekit.LiveOnly)
		if err != nil {
			t.Fatal(err)
		}
		return row.StageMedianDays
	}
	if read() != nil {
		t.Fatal("empty stage has a norm")
	}
	seedFourDayWins(t, e, owner, pipeline, open, won)
	if median := read(); median == nil || *median != 4 {
		t.Fatalf("median = %v, want four days", median)
	}
	if _, err := owner.Exec(context.Background(), `UPDATE deal SET closed_at=now()-interval '13 months' WHERE id=(SELECT id FROM deal WHERE pipeline_id=@pipeline AND status='won' LIMIT 1)`, pgx.StrictNamedArgs{"pipeline": pipeline}); err != nil {
		t.Fatal(err)
	}
	if read() != nil {
		t.Fatal("an old win met the floor")
	}
}
