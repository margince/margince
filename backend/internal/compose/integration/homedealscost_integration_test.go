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
const (
	homeDealsStatementCeiling = 122
	homeDealsRoundTripCeiling = 65
)

// homeDealsCost is what one read of GET /home/deals cost.
type homeDealsCost struct {
	statements, exchanges, roundTrips int64
	stages                            map[attention.StageKey]attention.StageCost
}

// meteredHomeDeals reads GET /home/deals as the fixture's seller on a pool of
// its own that counts protocol round trips. The first read warms the stores.
func (h *homeFixture) meteredHomeDeals(t *testing.T) homeDealsCost {
	t.Helper()
	cfg := h.e.Pool.Config()
	cfg.ShouldPing = func(context.Context, pgxpool.ShouldPingParams) bool { return false }
	cfg.MaxConnLifetime, cfg.MaxConnIdleTime, cfg.HealthCheckPeriod = 0, time.Hour, time.Hour
	// Framing is counted only on this isolated local test connection.
	cfg.ConnConfig.TLSConfig, cfg.ConnConfig.Fallbacks = nil, nil
	trips := testdb.CountRoundTrips(t, cfg)
	pool, err := testdb.OwnPoolFromConfig(h.e.Admin(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	svc := compose.NewAttentionService(pool, approvals.NewService(database.BindTo(pool, ids.From[ids.WorkspaceKind](h.e.WS))), func() time.Time { return homeNow })
	ctx := h.maskedReader()
	if _, err := svc.HomeDeals(ctx); err != nil {
		t.Fatal(err)
	}
	database.ForgetInstallationProof(pool)
	ctx, meter := database.WithStatementMeter(ctx)
	ctx, log := attention.WithStageCostLog(ctx)
	before := trips.Load()
	if _, err := svc.HomeDeals(ctx); err != nil {
		t.Fatal(err)
	}
	cost := meter.Cost()
	return homeDealsCost{statements: cost.Statements, exchanges: cost.Exchanges, roundTrips: trips.Load() - before, stages: log.Costs()}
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
