// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

// The time of GET /home/deals without the kept Home answer, per part, for each
// seller of the home-read-cost bench. The deal rows and the other work run in
// stages of their own, so the stage log splits one read into its parts.

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeDealsParts are the rows the new read adds to a seller's table.
var homeDealsParts = []string{"deal rows", "lead rows", "other work", "rest of read", "home deals read"}

// homeDealsBudgets are the budgets of the new read at p95 for 300 owned deals.
// The deal rows and the lead rows have their own budgets. The other work and the
// right column share the seller lanes' budget. The whole read has 300 ms.
var homeDealsBudgets = map[string]time.Duration{
	"deal rows": 130 * time.Millisecond, "lead rows": 40 * time.Millisecond, "other work": 65 * time.Millisecond, "home deals read": homeReadCostTotal,
}

// storeCostStandings stores every open deal's standing, as the nightly backfill
// does, so the read finds the rows a running installation has.
func storeCostStandings(t *testing.T, e *apptest.AppEnv) {
	t.Helper()
	ctx, passes := costStandingPasses(t, e)
	if err := passes.Sweep(ctx, true); err != nil {
		t.Fatalf("storing the standings of the seeded deals: %v", err)
	}
}

func costStandingPasses(t *testing.T, e *apptest.AppEnv) (context.Context, *dealstanding.Passes) {
	t.Helper()
	store := deals.NewStore(compose.InstallationDB(e.Pool), compose.DealsInstallation())
	status := compose.DealStatusForHomeReadCost(e.Pool, func() time.Time { return clocktest.Now(t) })
	stored := dealstatus.NewStoredStandings(status, store, dealstanding.OwnerSeat(compose.IdentityService(e.Pool)))
	passes := dealstanding.NewPasses(e.Pool, stored, store, slog.New(slog.DiscardHandler))
	// The backfill's own sweep, as the system actor the job runs as.
	ctx := principal.SystemActing(e.Ctx(context.Background()), "system:deal-standing")
	return ctx, passes
}

// stageTook is the time a stage held: its pgx time, its pool wait and its own work.
func stageTook(c attention.StageCost) time.Duration {
	return time.Duration((c.DB.Sum() + c.PoolWait.Sum() + c.App.Sum()) * float64(time.Second))
}

// firstReadSamples is how many new connections the first read is timed on.
const firstReadSamples = 5

// logFirstHomeRead times GET /home/deals as the first read of a new
// connection, which plans every statement, and sizes the SQL it plans.
func logFirstHomeRead(ctx context.Context, t *testing.T, m *costMeter) {
	t.Helper()
	cfg := m.pool.Config()
	sent := testdb.RecordStatements(cfg)
	pool, err := testdb.OwnPoolFromConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	at := clocktest.Now(t).UTC()
	svc := compose.NewAttentionService(pool, approvals.NewService(compose.InstallationDB(pool)), func() time.Time { return at })
	var texts []string
	times := make([]time.Duration, 0, firstReadSamples)
	for i := range firstReadSamples + 1 {
		pool.Reset()
		sent.Start()
		began := time.Now()
		if _, err := svc.HomeDeals(ctx); err != nil {
			t.Fatalf("GET /home/deals on a new connection failed: %v", err)
		}
		took := time.Since(began)
		// The first one also fills the process's own stores.
		if i == 0 {
			continue
		}
		times = append(times, took)
		texts, _, _ = sent.Recorded()
	}
	slices.Sort(times)
	size, large := testdb.DistinctSQL(texts)
	t.Logf("home-read-cost: first home deals read on a new connection: median %s of %d, %d KB of distinct SQL, %d statements over 8 KB",
		times[len(times)/2].Round(time.Millisecond), len(times), size/1000, large)
}

// measureHomeDeals runs GET /home/deals warm and answers the whole read and its
// parts. Other work is every lane stage and the right column. The rest is what
// no stage timed: the snapshot, the zone and the commit.
func measureHomeDeals(ctx context.Context, t *testing.T, m *costMeter) map[string]costResult {
	t.Helper()
	at := clocktest.Now(t).UTC()
	svc := compose.NewAttentionService(m.pool, approvals.NewService(compose.InstallationDB(m.pool)), func() time.Time { return at })
	out := map[string]costResult{}
	for _, name := range homeDealsParts {
		out[name] = costResult{Name: name, StatementsAreStable: true}
	}
	for i := range homeReadCostWarmup + homeReadCostRuns {
		mctx, stmts := database.WithStatementMeter(ctx)
		mctx, log := attention.WithStageCostLog(mctx)
		before := m.trips.Load()
		began := time.Now()
		if _, err := svc.HomeDeals(mctx); err != nil {
			t.Fatalf("GET /home/deals failed: %v", err)
		}
		took := time.Since(began)
		if i < homeReadCostWarmup {
			continue
		}
		cost := stmts.Cost()
		costs := log.Costs()
		rows := costs[attention.StageKey{Read: attention.ReadHomeDeals, Stage: "home_deal_rows"}]
		leadRows := costs[attention.StageKey{Read: attention.ReadHomeDeals, Stage: "home_lead_rows"}]
		var otherTook time.Duration
		var otherStatements, otherExchanges int64
		for key, c := range costs {
			if key.Read == attention.ReadHomeDeals && key.Stage != "home_deal_rows" && key.Stage != "home_lead_rows" && key.Stage != attention.OutsideStages {
				otherTook += stageTook(c)
				otherStatements += c.Statements
				otherExchanges += c.Exchanges
			}
		}
		times := map[string]time.Duration{"deal rows": stageTook(rows), "lead rows": stageTook(leadRows), "other work": otherTook, "home deals read": took}
		times["rest of read"] = took - times["deal rows"] - times["lead rows"] - times["other work"]
		for _, name := range homeDealsParts {
			r := out[name]
			r.Times = append(r.Times, times[name])
			out[name] = r
		}
		whole := out["home deals read"]
		whole.Statements, whole.Exchanges, whole.Trips = cost.Statements, cost.Exchanges, m.trips.Load()-before
		out["home deals read"] = whole
		rowsPart := out["deal rows"]
		rowsPart.Statements, rowsPart.Exchanges = rows.Statements, rows.Exchanges
		out["deal rows"] = rowsPart
		leadPart := out["lead rows"]
		leadPart.Statements, leadPart.Exchanges = leadRows.Statements, leadRows.Exchanges
		out["lead rows"] = leadPart
		otherPart := out["other work"]
		otherPart.Statements, otherPart.Exchanges = otherStatements, otherExchanges
		out["other work"] = otherPart
	}
	for _, name := range homeDealsParts {
		r := out[name]
		r.fill()
		out[name] = r
	}
	return out
}
