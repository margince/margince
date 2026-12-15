// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"context"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeReadCostRuns is how many times each part is timed for each seller.
const (
	homeReadCostRuns   = 50
	homeReadCostWarmup = 12
)

// homeReadCostBudgets are the budgets of #14856 at p95 for 300 owned deals.
var homeReadCostBudgets = map[string]time.Duration{
	"reader": 20 * time.Millisecond, "deals": 130 * time.Millisecond, "leads": 40 * time.Millisecond,
	"seller lanes": 50 * time.Millisecond, "right column": 15 * time.Millisecond,
}

// homeReadCostTotal is the budget of the whole read at p95, with 300 owned deals.
const homeReadCostTotal = 300 * time.Millisecond

// Stages of Home's read that belong to a budget row of the issue. A stage a
// row names that did not run in a read is reported as not run.
var (
	homeLaneStages = []string{
		"planned", "needs_you", "commitments", "follow_up_promises", "meetings_unreported", "bounces", "undelivered",
		"introductions", "notices", "notice_case", "domain_questions", "dsr", "did_not_run",
	}
	homeRightColumnStages = []string{"meetings", "meeting_horizon"}
)

// costMeter runs a read on a pool of its own that counts protocol round trips.
type costMeter struct {
	pool  *pgxpool.Pool
	trips *atomic.Int64
	sql   *sqlRecorder
}

// costResult is the timings and the cost of one part for one seller.
type costResult struct {
	Name                string
	Times               []time.Duration
	Statements, Trips   int64
	Exchanges           int64
	Skipped             string
	P50, P95, Min, Max  time.Duration
	StatementsAreStable bool
	// ColdStatements counts the same read when the installation proof is not yet held.
	ColdStatements int64
}

// TestHomeReadCost times the parts of the planned new Home read, without the
// kept Home answer, for three sellers with 2, 30 and 300 owned open deals.
//
//testdb:serial times reads against latency budgets, which parallel siblings would slow
func TestHomeReadCost(t *testing.T) {
	scale, err := dailyScale()
	if err != nil {
		t.Fatal(err)
	}
	e := apptest.SetupApp(t)
	if mode := e.Pool.Config().ConnConfig.DefaultQueryExecMode; mode != pgx.QueryExecModeCacheStatement {
		t.Fatalf("the app pool prepares statements in mode %q, want cache_statement: run through make home-read-cost", mode)
	}
	sellers, heavy := seedCostCorpus(t, e, scale)
	logCorpusCounts(t, e)

	meter := newCostMeter(t, e)
	for _, s := range sellers {
		t.Logf("home-read-cost: ===== seller with %d owned deals and %d leads =====", s.Deals, s.Leads)
		logMachineLoad(t, "before the timed reads")
		results := measureSeller(t, e, meter, s)
		logSellerTable(t, s, results)
		logOwnerPlans(t, e, meter, s)
		logCurrentMovesCallees(t, e, s)
	}
	logOwnerPlans(t, e, meter, costSeller{Seat: heavy, Deals: -1})
	biggest := sellers[len(sellers)-1]
	logLatestActivity(t, e, meter, biggest)
	logQueueSize(t, e, meter, biggest)
}

// seedCostCorpus writes the daily corpus and the three sellers on top of it.
// The admin session idles out while the corpus is written, so the seats are
// made first and sign in again afterwards.
func seedCostCorpus(t *testing.T, e *apptest.AppEnv, scale float64) ([]costSeller, Seat) {
	t.Helper()
	e.BootstrapWorkspace(t)
	e.DescribeCompany(t)
	logMachineLoad(t, "before the seed")
	seats := createDailySeats(t, e)
	stages := apptest.DefaultPipeline(t, e)
	sellerSeats := signInCostSellers(t, e, seats.Teams[0])
	start := time.Now()
	loadDailyCorpus(t, e, seats, scale).dropOrdinals()
	t.Logf("home-read-cost: corpus at scale %g in %s", scale, time.Since(start).Round(time.Second))

	colleague := seats.Reps[0]
	for _, seat := range append([]Seat{colleague}, sellerSeats...) {
		signInAgain(t, e, seat)
	}
	sellers := make([]costSeller, 0, len(costSellerSizes))
	for i, size := range costSellerSizes {
		sellers = append(sellers, seedCostSeller(t, e, sellerSeats[i], stages, colleague, size.deals, size.leads))
	}
	settleHomeCorpus(t, e)
	storeCostStandings(t, e)
	return sellers, heaviestOwner(t, e, seats)
}

// logMachineLoad notes the CPU count, because the timings of a shared machine
// are only as quiet as the machine was.
func logMachineLoad(t *testing.T, when string) {
	t.Helper()
	t.Logf("home-read-cost: cpus %s: %d", when, runtime.NumCPU())
}

func logCorpusCounts(t *testing.T, e *apptest.AppEnv) {
	t.Helper()
	var contactsN, companies, deals, openDeals, leads int
	if err := e.Owner.QueryRow(context.Background(), `SELECT
	        (SELECT count(*) FROM contact), (SELECT count(*) FROM company), (SELECT count(*) FROM deal),
	        (SELECT count(*) FROM deal WHERE status = 'open' AND archived_at IS NULL), (SELECT count(*) FROM lead)`).
		Scan(&contactsN, &companies, &deals, &openDeals, &leads); err != nil {
		t.Fatalf("counting the corpus: %v", err)
	}
	t.Logf("home-read-cost: corpus rows: %d contacts, %d companies, %d deals (%d open), %d leads", contactsN, companies, deals, openDeals, leads)
}

// newCostMeter opens a pool on the app's own settings that counts the protocol
// round trips of every read run through it. Idle pings and retirement are off.
func newCostMeter(t *testing.T, e *apptest.AppEnv) *costMeter {
	t.Helper()
	cfg := e.Pool.Config()
	cfg.ShouldPing = func(context.Context, pgxpool.ShouldPingParams) bool { return false }
	cfg.MaxConnLifetime, cfg.MaxConnLifetimeJitter = 0, 0
	cfg.MaxConnIdleTime = time.Hour
	cfg.HealthCheckPeriod = time.Hour
	// Framing is counted only on this isolated local test connection.
	cfg.ConnConfig.TLSConfig = nil
	cfg.ConnConfig.Fallbacks = nil
	trips := testdb.CountRoundTrips(t, cfg)
	rec := &sqlRecorder{inner: cfg.ConnConfig.Tracer}
	cfg.ConnConfig.Tracer = rec
	pool, err := testdb.OwnPoolFromConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &costMeter{pool: pool, trips: trips, sql: rec}
}

// sellerCtx is the context an HTTP request of this seat would carry: a human
// holding the seat's own grants and teams.
func sellerCtx(t *testing.T, e *apptest.AppEnv, s Seat) context.Context {
	t.Helper()
	uid := ids.MustParse(s.UserID)
	rbac, seat, err := identity.NewServiceFor(e.DB()).EffectiveAuthority(context.Background(), uid)
	if err != nil {
		t.Fatalf("reading the authority of %s: %v", s.Name, err)
	}
	ctx := principal.WithCorrelationID(context.Background(), ids.NewV7())
	return principal.WithActor(e.Ctx(ctx), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + uid.String(), UserID: uid,
		SeatType: seat, TeamIDs: rbac.TeamIDs, Permissions: rbac.Permissions,
	})
}

// measure runs fn warmup+runs times and records the last runs. The first
// warmup runs let every prepared statement leave its custom-plan trials, as
// the connections of a running server have. Statements and round trips come
// from the counters of the last timed run.
func (m *costMeter) measure(ctx context.Context, t *testing.T, name string, fn func(context.Context) error) costResult {
	t.Helper()
	res := costResult{Name: name, StatementsAreStable: true}
	for i := range homeReadCostWarmup + homeReadCostRuns {
		mctx, stmts := database.WithStatementMeter(ctx)
		before := m.trips.Load()
		began := time.Now()
		if err := fn(mctx); err != nil {
			res.Skipped = err.Error()
			t.Logf("home-read-cost: %s failed: %v", name, err)
			return res
		}
		took := time.Since(began)
		if i < homeReadCostWarmup {
			continue
		}
		cost := stmts.Cost()
		trips := m.trips.Load() - before
		if len(res.Times) > 0 && (cost.Statements != res.Statements || trips != res.Trips) {
			res.StatementsAreStable = false
		}
		res.Times = append(res.Times, took)
		res.Statements, res.Exchanges, res.Trips = cost.Statements, cost.Exchanges, trips
	}
	// One more run with the installation proof forgotten, which is how the
	// statement ceilings of the Worklist tests count a read.
	database.ForgetInstallationProof(m.pool)
	cold, coldMeter := database.WithStatementMeter(ctx)
	if err := fn(cold); err == nil {
		res.ColdStatements = coldMeter.Cost().Statements
	}
	res.fill()
	return res
}

func (r *costResult) fill() {
	if len(r.Times) == 0 {
		return
	}
	sorted := slices.Clone(r.Times)
	slices.Sort(sorted)
	r.Min, r.Max = sorted[0], sorted[len(sorted)-1]
	r.P50 = sorted[(len(sorted)+1)/2-1]
	r.P95 = sorted[int(math.Ceil(0.95*float64(len(sorted))))-1]
}

// measureSeller times every part of the planned read for one seller.
func measureSeller(t *testing.T, e *apptest.AppEnv, m *costMeter, s costSeller) map[string]costResult {
	t.Helper()
	ctx := sellerCtx(t, e, s.Seat)
	uid := ids.MustParse(s.Seat.UserID)
	results := map[string]costResult{}

	results["reader"] = m.measure(ctx, t, "reader", func(ctx context.Context) error {
		if _, _, err := identity.NewServiceFor(compose.InstallationDB(m.pool)).EffectiveAuthority(ctx, uid); err != nil {
			return err
		}
		return database.WithTx(ctx, m.pool, func(tx pgx.Tx) error {
			if _, err := identity.ZoneAppliedTx(ctx, tx); err != nil {
				return err
			}
			identity.BaseLanguageForRecord(ctx, tx)
			identity.ReaderLanguageForRecord(ctx, tx)
			return nil
		})
	})

	dealIDs := ownedOpenDealIDs(ctx, t, m, uid)
	if len(dealIDs) != s.Deals {
		t.Fatalf("seller %s owns %d open deals by the UNION read, seeded %d", s.Seat.Name, len(dealIDs), s.Deals)
	}
	status := compose.DealStatusForHomeReadCost(m.pool, time.Now)
	results["current moves"] = m.measure(ctx, t, "current moves", func(ctx context.Context) error {
		_, err := status.CurrentMoves(ctx, dealIDs)
		return err
	})
	results["owner query"] = m.measure(ctx, t, "owner query", func(ctx context.Context) error {
		_, err := ownedDealsUnion(ctx, m.pool, uid)
		return err
	})
	results["deals"] = m.measure(ctx, t, "deals", func(ctx context.Context) error {
		got, err := ownedDealsUnion(ctx, m.pool, uid)
		if err != nil {
			return err
		}
		_, err = status.CurrentMoves(ctx, got)
		return err
	})

	leadStore := contacts.NewStore(compose.InstallationDB(m.pool))
	results["leads"] = m.measure(ctx, t, "leads", func(ctx context.Context) error {
		return readOwnedLeads(ctx, leadStore, uid, s.Leads)
	})

	at := clocktest.Now(t).UTC()
	home := compose.NewAttentionService(m.pool, approvals.NewService(compose.InstallationDB(m.pool)), func() time.Time { return at }).
		OmittingRelationships().ShapedForHome()
	lanes, right, whole := measureHomeLanes(ctx, t, m, home)
	results["seller lanes"], results["right column"], results["whole read today"] = lanes, right, whole
	maps.Copy(results, measureHomeDeals(ctx, t, m))
	return results
}

func ownedOpenDealIDs(ctx context.Context, t *testing.T, m *costMeter, uid ids.UUID) []ids.UUID {
	t.Helper()
	got, err := ownedDealsUnion(ctx, m.pool, uid)
	if err != nil {
		t.Fatalf("reading the seller's deals: %v", err)
	}
	return got
}

// The owner query the new read would use: two indexed arms joined by UNION.
const ownedDealsUnionSQL = `SELECT d.id FROM deal d
	      WHERE d.owner_id = $1 AND d.status = 'open' AND d.archived_at IS NULL
	      UNION
	      SELECT d.id FROM deal d JOIN company c ON c.id = d.company_id
	      WHERE c.owner_id = $1 AND d.status = 'open' AND d.archived_at IS NULL AND c.archived_at IS NULL`

// ownedDealsUnion is the deals the reader owns or whose company the reader owns.
func ownedDealsUnion(ctx context.Context, pool *pgxpool.Pool, uid ids.UUID) ([]ids.UUID, error) {
	var out []ids.UUID
	err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, ownedDealsUnionSQL, uid)
		if err != nil {
			return err
		}
		defer rows.Close()
		out = out[:0]
		for rows.Next() {
			var id ids.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			out = append(out, id)
		}
		return rows.Err()
	})
	return out, err
}

// readOwnedLeads reads every lead the reader owns, page by page, as the lead
// list's work queue orders them: deadline state first, then score.
func readOwnedLeads(ctx context.Context, store *contacts.Store, uid ids.UUID, want int) error {
	owner := ids.From[ids.UserKind](uid)
	limit := 200
	in := contacts.ListLeadsInput{OwnerID: &owner, Limit: &limit}
	total := 0
	for {
		page, next, err := store.ListLeads(ctx, in)
		if err != nil {
			return err
		}
		total += len(page)
		if !next.HasMore {
			break
		}
		in.Cursor = &next.NextCursor
	}
	if total < want {
		return fmt.Errorf("the lead read returned %d leads, want at least %d", total, want)
	}
	return nil
}

// measureHomeLanes runs Home's whole read and takes the seller lanes and the
// right column out of its stage log. The time of a stage is its pgx time, its
// pool wait and the rest of its own work.
func measureHomeLanes(ctx context.Context, t *testing.T, m *costMeter, home *attention.Service) (lanes, right, whole costResult) {
	t.Helper()
	lanes, right = costResult{Name: "seller lanes", StatementsAreStable: true}, costResult{Name: "right column", StatementsAreStable: true}
	whole = costResult{Name: "whole read today", StatementsAreStable: true}
	for i := range homeReadCostWarmup + homeReadCostRuns {
		mctx, stmts := database.WithStatementMeter(ctx)
		mctx, log := attention.WithStageCostLog(mctx)
		before := m.trips.Load()
		began := time.Now()
		if _, err := home.WorklistView(mctx, "today", "mine", "all", ids.UUID{}, 100, ""); err != nil {
			t.Fatalf("Home's read failed: %v", err)
		}
		took := time.Since(began)
		if i < homeReadCostWarmup {
			continue
		}
		cost := stmts.Cost()
		whole.Times = append(whole.Times, took)
		whole.Statements, whole.Exchanges, whole.Trips = cost.Statements, cost.Exchanges, m.trips.Load()-before
		costs := log.Costs()
		for _, group := range []struct {
			res    *costResult
			stages []string
		}{{&lanes, homeLaneStages}, {&right, homeRightColumnStages}} {
			var took time.Duration
			var statements, exchanges int64
			for key, c := range costs {
				if key.Read != attention.ReadWorklist || !slices.Contains(group.stages, key.Stage) {
					continue
				}
				took += time.Duration((c.DB.Sum() + c.PoolWait.Sum() + c.App.Sum()) * float64(time.Second))
				statements += c.Statements
				exchanges += c.Exchanges
			}
			group.res.Times = append(group.res.Times, took)
			group.res.Statements, group.res.Exchanges = statements, exchanges
		}
		if i == homeReadCostWarmup+homeReadCostRuns-1 {
			var ran, absent []string
			for _, stage := range append(slices.Clone(homeLaneStages), homeRightColumnStages...) {
				if c, ok := costs[attention.StageKey{Read: attention.ReadWorklist, Stage: stage}]; ok {
					ran = append(ran, fmt.Sprintf("%s=%dstmt/%dexch/%.1fms", stage, c.Statements, c.Exchanges,
						(c.DB.Sum()+c.PoolWait.Sum()+c.App.Sum())*1000))
				} else {
					absent = append(absent, stage)
				}
			}
			t.Logf("home-read-cost: lane stages (last run): %s", strings.Join(ran, " "))
			t.Logf("home-read-cost: lane stages that did not run in Home's read: %s", strings.Join(absent, " "))
			var other []string
			for key, c := range costs {
				if slices.Contains(homeLaneStages, key.Stage) || slices.Contains(homeRightColumnStages, key.Stage) {
					continue
				}
				other = append(other, fmt.Sprintf("%s=%dstmt/%dexch/%.1fms", key.Stage, c.Statements, c.Exchanges,
					(c.DB.Sum()+c.PoolWait.Sum()+c.App.Sum())*1000))
			}
			slices.Sort(other)
			t.Logf("home-read-cost: other stages of Home's read today (last run): %s", strings.Join(other, " "))
		}
	}
	lanes.fill()
	right.fill()
	whole.fill()
	return lanes, right, whole
}

func logSellerTable(t *testing.T, s costSeller, results map[string]costResult) {
	t.Helper()
	var b strings.Builder
	fmt.Fprintf(&b, "home-read-cost: seller %d deals, %d runs\n", s.Deals, homeReadCostRuns)
	fmt.Fprintf(&b, "  %-14s %9s %9s %9s %6s %6s %6s %6s %s\n", "part", "p50 ms", "p95 ms", "budget", "stmts", "exch", "trips", "cold", "note")
	var sum50, sum95 time.Duration
	for _, name := range []string{"reader", "deals", "leads", "seller lanes", "right column"} {
		r := results[name]
		budget := "-"
		if b, ok := homeReadCostBudgets[name]; ok {
			budget = fmt.Sprintf("%.0f", ms(b))
		}
		note := r.Skipped
		if !r.StatementsAreStable && r.Skipped == "" {
			note = "statements varied between runs"
		}
		trips := fmt.Sprint(r.Trips)
		if name == "seller lanes" || name == "right column" {
			trips = "-"
		}
		fmt.Fprintf(&b, "  %-14s %9.1f %9.1f %9s %6d %6d %6s %6s %s\n", name, ms(r.P50), ms(r.P95), budget, r.Statements, r.Exchanges, trips, coldCount(r), note)
		sum50, sum95 = sum50+r.P50, sum95+r.P95
	}
	fmt.Fprintf(&b, "  %-14s %9.1f %9.1f %9.0f\n", "sum of parts", ms(sum50), ms(sum95), ms(homeReadCostTotal))
	for _, name := range homeDealsParts {
		r := results[name]
		budget := "-"
		if b, ok := homeDealsBudgets[name]; ok {
			budget = fmt.Sprintf("%.0f", ms(b))
		}
		trips := "-"
		if name == "home deals read" {
			trips = fmt.Sprint(r.Trips)
		}
		fmt.Fprintf(&b, "  %-14s %9.1f %9.1f %9s %6d %6d %6s %6s %s\n", name, ms(r.P50), ms(r.P95), budget, r.Statements, r.Exchanges, trips, "-", "(GET /home/deals)")
	}
	for _, name := range []string{"current moves", "owner query", "whole read today"} {
		r := results[name]
		fmt.Fprintf(&b, "  %-14s %9.1f %9.1f %9s %6d %6d %6d %6s %s\n", name, ms(r.P50), ms(r.P95), "-", r.Statements, r.Exchanges, r.Trips, coldCount(r), insideNote(name))
	}
	t.Log(b.String())
}

func insideNote(name string) string {
	if name == "whole read today" {
		return "(Home's whole read today, not part of the new read)"
	}
	return "(inside deals)"
}

func coldCount(r costResult) string {
	if r.ColdStatements == 0 {
		return "-"
	}
	return fmt.Sprint(r.ColdStatements)
}
