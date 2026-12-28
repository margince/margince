// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The cost of GET /home/deals in statements and protocol round trips, for a
// seller with 2, 30 and 300 owned deals. The 30 and 300 sellers hold the
// 30-deal fixture, so every part of the read has rows to read.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The ceilings of the read are the measured count on the 30-deal fixture, so
// any added statement or round trip fails. Lower them in the diff that removes
// a statement or a round trip. One of each reads the deal owners' zones.
// The live win chance costs the same however many deals have no review.
const (
	homeDealsStatementCeiling = 127
	homeDealsRoundTripCeiling = 70
)

// The ceilings of the first read on a new connection, which plans every
// statement text it sends. The planner's time follows the size of those texts.
// That size is the same on every machine.
const (
	homeFirstReadSQLCeilingKB    = 360
	homeFirstReadLargeStatements = 10
)

// homeDealsCost is what one read of GET /home/deals cost.
type homeDealsCost struct {
	statements, exchanges, roundTrips int64
	stages                            map[attention.StageKey]attention.StageCost
	// sql is the text of every statement sent, in order.
	sql    []string
	took   time.Duration
	rows   int
	folded int
}

// homeMeter runs GET /home/deals as the fixture's seller on a pool of its own.
// The pool counts protocol round trips and notes the text of each statement.
type homeMeter struct {
	pool  *pgxpool.Pool
	trips *atomic.Int64
	sql   *testdb.StatementRecorder
	svc   *attention.Service
	ctx   context.Context
}

func (h *homeFixture) homeMeter(t *testing.T) *homeMeter {
	t.Helper()
	cfg := h.e.Pool.Config()
	cfg.ShouldPing = func(context.Context, pgxpool.ShouldPingParams) bool { return false }
	cfg.MaxConnLifetime, cfg.MaxConnIdleTime, cfg.HealthCheckPeriod = 0, time.Hour, time.Hour
	// Framing is counted only on this isolated local test connection.
	cfg.ConnConfig.TLSConfig, cfg.ConnConfig.Fallbacks = nil, nil
	m := &homeMeter{trips: testdb.CountRoundTrips(t, cfg), sql: testdb.RecordStatements(cfg), ctx: h.maskedReader()}
	pool, err := testdb.OwnPoolFromConfig(h.e.Admin(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	m.pool = pool
	m.svc = compose.NewAttentionService(pool, approvals.NewService(database.BindTo(pool, ids.From[ids.WorkspaceKind](h.e.WS))), func() time.Time { return homeNow })
	return m
}

// read runs the read once and answers what it cost.
func (m *homeMeter) read(t *testing.T) homeDealsCost {
	t.Helper()
	database.ForgetInstallationProof(m.pool)
	ctx, meter := database.WithStatementMeter(m.ctx)
	ctx, log := attention.WithStageCostLog(ctx)
	before, began := m.trips.Load(), time.Now()
	m.sql.Start()
	home, err := m.svc.HomeDeals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(began)
	sent, _, _ := m.sql.Recorded()
	cost := meter.Cost()
	folded := 0
	if home.Leads.Folded != nil {
		folded = home.Leads.Folded.Count
	}
	return homeDealsCost{
		folded:     folded,
		statements: cost.Statements, exchanges: cost.Exchanges, roundTrips: m.trips.Load() - before,
		stages: log.Costs(), sql: sent, took: took, rows: len(home.Deals),
	}
}

// meteredHomeDeals is the cost of the read on a connection that served it before.
func (h *homeFixture) meteredHomeDeals(t *testing.T) homeDealsCost {
	t.Helper()
	m := h.homeMeter(t)
	m.read(t)
	return m.read(t)
}

// logStages prints the stages of one read, the busiest first.
func (c homeDealsCost) logStages(t *testing.T, label string) {
	t.Helper()
	keys := slices.SortedFunc(maps.Keys(c.stages), func(a, b attention.StageKey) int {
		return int(c.stages[b].Exchanges-c.stages[a].Exchanges)*1000 + int(c.stages[b].Statements-c.stages[a].Statements)
	})
	t.Logf("%s: %d statements, %d exchanges, %d round trips", label, c.statements, c.exchanges, c.roundTrips)
	for _, key := range keys {
		if s := c.stages[key]; s.Statements > 0 {
			t.Logf("  %-24s %3d statements %3d exchanges", key.Stage, s.Statements, s.Exchanges)
		}
	}
}

// grow adds owned quiet deals to the fixture's seller, with a stored standing each.
func (h *homeFixture) grow(t *testing.T, total int) {
	t.Helper()
	stages := h.openStages()
	var added []ids.UUID
	for i := len(h.deal); i < total; i++ {
		id := h.e.SeedDeal(t, fmt.Sprintf("Grown %d", i), h.pipeline, stages[i%len(stages)], &h.e.Rep1)
		added = append(added, id)
	}
	newStoredEnv(t, h.e, homeNow).recompute(t, added)
}

// plainHomeSeller is a seller with n owned deals, each with a stored standing.
func plainHomeSeller(t *testing.T, n int) *homeFixture {
	t.Helper()
	e := integration.Setup(t)
	h := &homeFixture{requestWorld: newRequestWorld(t, e), deal: map[string]ids.UUID{}}
	for i := range n {
		h.deal[fmt.Sprint(i)] = e.SeedDeal(t, fmt.Sprintf("Plain %d", i), h.pipeline, h.open, &e.Rep1)
	}
	newStoredEnv(t, e, homeNow).recompute(t, slices.Collect(maps.Values(h.deal)))
	return h
}

// costOf is what GET /home/deals costs a seller with n owned deals. From 30 up
// the seller holds the 30-deal fixture.
func costOf(t *testing.T, n int) homeDealsCost {
	t.Helper()
	var h *homeFixture
	if n < 30 {
		h = plainHomeSeller(t, n)
	} else {
		h = buildHomeFixture(t, "en", smallMail)
		newStoredEnv(t, h.e, homeNow).recompute(t, slices.Collect(maps.Values(h.deal)))
		h.grow(t, n)
	}
	cost := h.meteredHomeDeals(t)
	cost.logStages(t, fmt.Sprintf("GET /home/deals, %d owned deals", n))
	return cost
}

// The read stays inside its ceilings for 2, 30 and 300 owned deals, and the
// count of statements grows by at most one for each 200 deals.
func TestHomeDealsStaysWithinItsStatementAndRoundTripCeilings(t *testing.T) {
	t.Parallel()
	costs := map[int]homeDealsCost{}
	for _, n := range []int{2, 30, 300} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			t.Parallel()
			cost := costOf(t, n)
			if cost.statements > homeDealsStatementCeiling {
				t.Errorf("%d deals: %d statements, ceiling %d", n, cost.statements, homeDealsStatementCeiling)
			}
			if cost.roundTrips > homeDealsRoundTripCeiling {
				t.Errorf("%d deals: %d round trips, ceiling %d", n, cost.roundTrips, homeDealsRoundTripCeiling)
			}
			homeCostsMu.Lock()
			costs[n] = cost
			homeCostsMu.Unlock()
		})
	}
	t.Cleanup(func() {
		if grown := costs[300].roundTrips - costs[30].roundTrips; grown > 0 {
			t.Errorf("300 deals cost %d round trips more than 30: round trips must not grow with the number of deals", grown)
		}
		if grown := costs[300].statements - costs[30].statements; grown > 1 {
			t.Errorf("300 deals cost %d statements more than 30: at most one more per 200 deals", grown)
		}
	})
}

var homeCostsMu sync.Mutex

// A connection that has not served Home plans each distinct statement text, so
// the texts stay inside their ceilings. The time is logged and gates nothing.
func TestTheFirstHomeReadOnANewConnectionPlansABoundedAmountOfSQL(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	newStoredEnv(t, h.e, homeNow).recompute(t, slices.Collect(maps.Values(h.deal)))
	m := h.homeMeter(t)
	// The first read fills the process's own stores. The reset then closes the
	// connection, so the next read plans everything again.
	m.read(t)
	m.pool.Reset()
	first := m.read(t)
	later := m.read(t)
	size, large := testdb.DistinctSQL(first.sql)
	t.Logf("first read on a new connection: %s, %d KB of distinct SQL, %d statements over 8 KB, %d round trips; the next read: %s",
		first.took.Round(time.Millisecond), size/1000, large, first.roundTrips, later.took.Round(time.Millisecond))
	first.logStages(t, "first read")
	if size > homeFirstReadSQLCeilingKB*1000 {
		t.Errorf("the first read sends %d bytes of distinct SQL, ceiling %d KB", size, homeFirstReadSQLCeilingKB)
	}
	if large > homeFirstReadLargeStatements {
		t.Errorf("the first read sends %d statements over 8 KB, ceiling %d", large, homeFirstReadLargeStatements)
	}
}

// Every deal is on the seller's account. Its owner's zone is read with all the
// others', so more owners cost no more statements.
func TestHomeDealsCostTheSameForOneFiveAndThirtyOwners(t *testing.T) {
	t.Parallel()
	h := plainHomeSeller(t, 30)
	account := h.e.SeedCompany(t, "Shared account", &h.e.Rep1)
	h.e.WsExec(t, `UPDATE deal SET company_id = $1`, account)
	m := h.homeMeter(t)
	want := int64(0)
	for _, owners := range []int{1, 5, 30} {
		h.e.WsExec(t, `WITH seat AS (
			INSERT INTO app_user (id, email, display_name, email_domain_folded, timezone)
			SELECT gen_random_uuid(), 'owner' || g || 'of' || $1::int || '@authz.test', 'Owner', 'authz.test', 'Asia/Tokyo'
			  FROM generate_series(1, $1::int) g RETURNING id),
			placed AS (SELECT id, row_number() OVER () - 1 AS n FROM seat),
			owned AS (SELECT id, row_number() OVER (ORDER BY id) - 1 AS n FROM deal)
			UPDATE deal SET owner_id = placed.id FROM owned JOIN placed ON placed.n = owned.n % $1::int WHERE deal.id = owned.id`, owners)
		m.read(t)
		cost := m.read(t)
		if cost.rows != 30 {
			t.Fatalf("%d owners: Home lists %d deals, want 30", owners, cost.rows)
		}
		if want == 0 {
			want = cost.statements
		}
		if cost.statements != want {
			t.Errorf("%d owners: %d statements, want the %d one owner costs", owners, cost.statements, want)
		}
	}
}

func TestAdministratorHomeCost(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	newStoredEnv(t, h.e, homeNow).recompute(t, slices.Collect(maps.Values(h.deal)))
	m := h.homeMeter(t)
	m.ctx = h.e.As(h.e.Rep1, []ids.UUID{h.e.Team1}, integration.AdminPerms)
	h.e.WsExec(t, `INSERT INTO lead(full_name,company_name,email,title,status,source,captured_by,owner_id,score,created_at)
 SELECT 'Reader '||i, 'Account '||i, 'reader'||i||'@example.test','Manager','new','manual','human:x',$1,i%100,$2 FROM generate_series(1,3000) i`, h.e.Rep1, homeNow)
	m.read(t)
	cost := m.read(t)
	cost.logStages(t, "administrator")
	t.Logf("total %s, folded %d", cost.took, cost.folded)
	// The companies of the rows' deals are one statement in the batch that names the rows.
	if cost.statements > 158 || cost.exchanges > 79 || cost.roundTrips > 79 {
		t.Error("administrator Home exceeded 158 statements or 79 round trips")
	}
	for stage, limit := range map[string]int64{"home_deal_rows": 61, "planned": 8, "row_names": 4, "capture_health": 5, "ai_work_health": 3, "booking_health": 3} {
		var statements int64
		for key, part := range cost.stages {
			if key.Stage == stage {
				statements += part.Statements
			}
		}
		if statements == 0 || statements > limit {
			t.Errorf("administrator %s ran %d statements, want 1 to %d", stage, statements, limit)
		}
	}
	if cost.folded < 3000 {
		t.Fatalf("only %d quiet leads", cost.folded)
	}
}
