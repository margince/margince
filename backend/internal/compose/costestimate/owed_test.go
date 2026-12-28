// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
)

func owedEstimator(totals *fakeTotals, rates fakeRates, bound bool) *Estimator {
	ladder := fakeLadder{tiers: map[ai.Tier]ai.ModelRef{}, ladders: map[ai.Task][]ai.Tier{ai.TaskOwedVerdict: {ai.TierCheapCloud}}}
	if bound {
		ladder.tiers[ai.TierCheapCloud] = ai.ModelRef{Provider: "gemini", Model: "flash"}
	}
	return estimatorFor(totals, rates, ladder, 0, fakeYields{})
}

func TestEstimateOwedVerdictsPricesObservedCallsPerBatch(t *testing.T) {
	served := ai.ServedTaskTotal{
		Task: ai.TaskOwedVerdict, Tier: ai.TierCheapCloud, Provider: "gemini", ModelID: "flash",
		TokensIn: 4_000_000, TokensOut: 40_000, Calls: 4, CompletedCalls: 4,
	}
	totals := &fakeTotals{rows: []ai.ServedTaskTotal{served}}
	e := owedEstimator(totals, fakeRates{rateKey("gemini", "flash"): pricedRate}, true)

	// 25 messages are 3 calls of up to ten.
	got, err := e.EstimateOwedVerdicts(context.Background(), 25)
	if err != nil {
		t.Fatal(err)
	}
	want := ai.PriceCalls(usageOf(served), served.Calls, *pricedRate) * 3 / 4 / microsPerMinor
	if !got.HasCost || got.Quality != QualityObserved || got.CostMinor != want || got.Currency != "USD" {
		t.Fatalf("got %+v, want observed cost %d", got, want)
	}
	if len(totals.got) != 1 || totals.got[0] != ai.TaskOwedVerdict {
		t.Fatalf("asked for %v, want only owed_verdict", totals.got)
	}
}

func TestEstimateOwedVerdictsFallsToTheFloorWithoutHistory(t *testing.T) {
	e := owedEstimator(&fakeTotals{}, fakeRates{rateKey("gemini", "flash"): pricedRate}, true)
	got, err := e.EstimateOwedVerdicts(context.Background(), 11)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quality != QualityHeuristic || !got.HasCost || got.InputTokens != int64(2*owedCallFloor.TokensIn) {
		t.Fatalf("got %+v, want a heuristic price over two calls", got)
	}
}

func TestEstimateOwedVerdictsUnboundLadderSurfacesTokensOnly(t *testing.T) {
	e := owedEstimator(&fakeTotals{}, fakeRates{}, false)
	got, err := e.EstimateOwedVerdicts(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.HasCost || got.InputTokens != int64(owedCallFloor.TokensIn) {
		t.Fatalf("got %+v, want tokens without a cost", got)
	}
}

func TestEstimateOwedVerdictsOfNothingIsFree(t *testing.T) {
	totals := &fakeTotals{}
	got, err := owedEstimator(totals, fakeRates{}, true).EstimateOwedVerdicts(context.Background(), 0)
	if err != nil || got.HasCost || got.InputTokens != 0 || totals.got != nil {
		t.Fatalf("got %+v, %v, want nothing priced and no history read", got, err)
	}
}
