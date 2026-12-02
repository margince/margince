// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/forecasting"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// PRICED is amount_minor and CONVERTED is base_minor. A priced deal that
// cannot be converted is the one population the two answers differ on. The
// share recompute and forecasting.Compute both write these counts: Compute in
// Go over rows it holds, the recompute as an aggregate under a per-recipient
// `FILTER`. They cannot be one helper, so the test asserts the two equal,
// which fails whichever one drifts.
func TestASharedSnapshotSplitsByProbabilitySourceAndKeepsItsThreshold(t *testing.T) {
	t.Parallel()
	const priced = 100_000
	e := setupForecast(t)
	e.seedDealClosingWithin(t, "Follows its stage", &e.Rep1, priced)
	e.seedDealClosingWithin(t, "Set by hand", &e.Rep1, priced)
	if _, err := e.owner.Exec(context.Background(), `UPDATE deal
		SET win_probability_override = 30, win_probability_set_by = 'human'
		WHERE name = 'Set by hand'`); err != nil {
		t.Fatal(err)
	}

	id := e.freezeWorkspace(t)
	shared := e.readShared(snapshotWriterCtx(e.WS), t, id).Readings

	var stored int
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT likely_threshold FROM forecast_snapshot WHERE id = $1`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == 0 || shared.LikelyThreshold != stored {
		t.Errorf("the shared snapshot reads threshold %d, want the %d it was frozen under", shared.LikelyThreshold, stored)
	}
	human := shared.BySource[forecasting.SourceHuman]
	if human.OpenMinor != priced {
		t.Errorf("the hand-set deal sums %d open, want %d", human.OpenMinor, priced)
	}
	var open, weighted int64
	for _, total := range shared.BySource {
		open += total.OpenMinor
		weighted += total.WeightedMinor
	}
	if open != shared.OpenMinor || weighted != shared.WeightedMinor {
		t.Errorf("by-source totals sum to %d open and %d weighted, want the snapshot's %d and %d",
			open, weighted, shared.OpenMinor, shared.WeightedMinor)
	}
}

func TestASharedSnapshotCountsPricingRatherThanConversion(t *testing.T) {
	t.Parallel()
	const priced = 100_000
	e := setupForecast(t)
	e.seedDealClosingWithin(t, "Convertible", &e.Rep1, priced)
	e.seedDealPricedIn(t, "Priced in francs", &e.Rep1, priced, "CHF")
	// A third deal on another team. The narrowed read below then counts fewer
	// rows than the whole state. So the count rides the visibility clause of
	// its siblings and is not taken over the table.
	e.seedDealClosingWithin(t, "Another team's", &e.Rep3, priced)
	e.seedID(t, `INSERT INTO deal (id, name, pipeline_id, stage_id, owner_id, amount_minor, currency, fx_rate_to_base, status, closed_at, source, captured_by) VALUES ($1, 'Won', $2, $3, $4, $5, 'EUR', 1, 'won', now(), 'manual', 'human:x')`, e.pipeline, e.stages[20], e.Rep1, priced)
	id := e.freezeWorkspace(t)
	whole := e.readShared(snapshotWriterCtx(e.WS), t, id).Readings

	if whole.EligibleCount != 3 {
		t.Fatalf("the frozen state holds %d eligible deals, want the 3 seeded", whole.EligibleCount)
	}
	if whole.FxMissingCount != 1 {
		t.Fatalf("%d deals are unconvertible, want the 1 priced in francs", whole.FxMissingCount)
	}
	if whole.PricedCount != 3 {
		t.Errorf("priced_count = %d, want 3 — ALL THREE carry an amount, and the unconvertible "+
			"one is already reported by fx_missing_count; counting conversion here tells a "+
			"recipient the total misses two deals when it misses one", whole.PricedCount)
	}

	// The declared mirror: what the recipient is re-summed equals what the
	// writer froze. Read off the stored row rather than restated, so a change
	// to either side reds this.
	var stored forecasting.Readings
	if err := forecasting.NewStore(InstallationDB(e.Pool)).InTx(snapshotWriterCtx(e.WS),
		func(ctx context.Context, tx pgx.Tx) error {
			return tx.QueryRow(ctx,
				`SELECT eligible_count, priced_count, fx_missing_count
				 FROM forecast_snapshot WHERE id = $1`, id).
				Scan(&stored.EligibleCount, &stored.PricedCount, &stored.FxMissingCount)
		}); err != nil {
		t.Fatalf("reading the frozen row: %v", err)
	}
	if whole.PricedCount != stored.PricedCount || whole.EligibleCount != stored.EligibleCount ||
		whole.FxMissingCount != stored.FxMissingCount {
		t.Errorf("the recompute answers eligible=%d priced=%d fx_missing=%d and the row "+
			"forecasting.Compute froze says %d/%d/%d — the two writers of these counts have "+
			"come to mean different things",
			whole.EligibleCount, whole.PricedCount, whole.FxMissingCount,
			stored.EligibleCount, stored.PricedCount, stored.FxMissingCount)
	}

	// And under narrowing, because a count is a disclosure. The changed
	// predicate sits inside the visibility clause of every sibling aggregate.
	// A count taken over the table would tell a team-scoped recipient how many
	// deals exist outside their population.
	narrow := e.readShared(e.forecastReader(
		e.dealReadCtx(e.Rep1, []ids.UUID{e.Team1}, principal.RowScopeTeam)), t, id).Readings
	if narrow.PricedCount != 2 {
		t.Errorf("a team-scoped recipient counted %d priced deals, want their own team's 2 — "+
			"the count must narrow with the rows it counts", narrow.PricedCount)
	}
	if narrow.EligibleCount != 2 {
		t.Errorf("a team-scoped recipient counted %d eligible deals, want 2", narrow.EligibleCount)
	}
}
