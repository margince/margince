// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

type reviewMeter struct {
	sql       *testdb.StatementRecorder
	wire      *testdb.RoundTripMeter
	warmCalls int
}

func (m *reviewMeter) attach(t *testing.T) func(*pgxpool.Config) {
	return func(cfg *pgxpool.Config) {
		cfg.ConnConfig.TLSConfig, cfg.ConnConfig.Fallbacks = nil, nil
		m.wire = testdb.MeterRoundTrips(t, cfg, 0)
		m.sql = testdb.RecordStatements(cfg)
	}
}

func (m *reviewMeter) sample(t *testing.T, label string, work func()) time.Duration {
	t.Helper()
	sent := m.wire.Sent.Load()
	bytes, rows, trips, db := m.wire.Received.Load(), m.wire.Rows.Load(), m.wire.Trips.Load(), m.wire.ServerTime()
	m.sql.Start()
	elapsed := timed(work)
	statements, _, _ := m.sql.Recorded()
	if label == "warm" {
		m.warmCalls = max(m.warmCalls, len(statements))
	}
	seen := map[string]bool{}
	size, repeated := 0, 0
	for _, sql := range statements {
		size += len(sql)
		if seen[sql] {
			repeated += len(sql)
		}
		seen[sql] = true
	}
	if size == 0 || m.wire.Received.Load() == bytes {
		t.Fatalf("%s: empty database trace", label)
	}
	t.Logf("review-cost %s sql=%d repeated_bytes=%d calls=%d repeats=%d trips=%d sent=%d received=%d rows=%d server=%v elapsed=%v",
		label, size, repeated, len(statements), len(statements)-len(seen), m.wire.Trips.Load()-trips, m.wire.Sent.Load()-sent, m.wire.Received.Load()-bytes, m.wire.Rows.Load()-rows, m.wire.ServerTime()-db, elapsed)
	return elapsed
}

// Each cold sample has its own app and cleared connection. Warm samples reuse the last app.
func measureReviewHome(t *testing.T, e *apptest.AppEnv) int {
	var calls int
	t.Helper()
	cold, warm := costResult{Name: "cold"}, costResult{Name: "warm"}
	for i := range growthColdRounds {
		meter := new(reviewMeter)
		app := coldBootWith(t, e, meter.attach(t))
		read := func() {
			var out json.RawMessage
			mustCall(t, app, "GET", "/v1/home/deals", nil, http.StatusOK, &out)
			if len(out) == 0 {
				t.Fatal("empty Home response")
			}
		}
		cold.Times = append(cold.Times, meter.sample(t, cold.Name, read))
		if i == growthColdRounds-1 {
			for range 20 {
				warm.Times = append(warm.Times, meter.sample(t, warm.Name, read))
			}
		}
		calls = max(calls, meter.warmCalls)
		meter.sample(t, "home-sequence", func() {
			for _, call := range homeCalls(dailyInput{}) {
				var out json.RawMessage
				mustCall(t, app, "GET", call.Path, nil, http.StatusOK, &out)
			}
		})
		app.Close()
	}
	for _, result := range []costResult{cold, warm} {
		result.fill()
		t.Logf("review-home %s n=%d p50=%v p95=%v", result.Name, len(result.Times), result.P50, result.P95)
	}
	return calls
}
