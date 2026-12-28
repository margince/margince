// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// The two calls differ in every field, so one priced as the other shows.
var (
	verdictCall  = ReviewCall{Task: ai.TaskOwedVerdict, BatchSize: 10, SystemChars: 4000, MessageChars: 2100, AnswerTokens: 12}
	classifyCall = ReviewCall{Task: ai.TaskCaptureClassify, BatchSize: 5, SystemChars: 2400, MessageChars: 1500, AnswerTokens: 8}
)

func reviewEstimator(totals *fakeTotals, rates fakeRates, bound bool) *Estimator {
	ladder := fakeLadder{tiers: map[ai.Tier]ai.ModelRef{}, ladders: map[ai.Task][]ai.Tier{
		ai.TaskOwedVerdict: {ai.TierCheapCloud}, ai.TaskCaptureClassify: {ai.TierCheapCloud},
	}}
	if bound {
		ladder.tiers[ai.TierCheapCloud] = ai.ModelRef{Provider: "gemini", Model: "flash"}
	}
	return estimatorFor(totals, rates, ladder, 0, fakeYields{})
}

func TestEstimateReviewPricesTheTasksOwnObservedCallsPerBatch(t *testing.T) {
	for _, tc := range []struct {
		call  ReviewCall
		calls int64
	}{{verdictCall, 3}, {classifyCall, 5}} {
		served := ai.ServedTaskTotal{
			Task: tc.call.Task, Tier: ai.TierCheapCloud, Provider: "gemini", ModelID: "flash",
			TokensIn: 4_000_000, TokensOut: 40_000, Calls: 4, CompletedCalls: 4,
		}
		totals := &fakeTotals{rows: []ai.ServedTaskTotal{served}}
		got, err := reviewEstimator(totals, fakeRates{rateKey("gemini", "flash"): pricedRate}, true).EstimateReview(context.Background(), tc.call, 25)
		if err != nil {
			t.Fatal(err)
		}
		want := ai.PriceCalls(usageOf(served), served.Calls, *pricedRate) * tc.calls / 4 / microsPerMinor
		if !got.HasCost || got.Quality != QualityObserved || got.CostMinor != want || got.Currency != "USD" {
			t.Errorf("%s: got %+v, want observed cost %d", tc.call.Task, got, want)
		}
		if len(totals.got) != 1 || totals.got[0] != tc.call.Task {
			t.Errorf("%s: asked for the history of %v", tc.call.Task, totals.got)
		}
	}
}

func TestEstimateReviewFallsToTheFloorWithoutHistory(t *testing.T) {
	// 11 messages are two verdict calls of 6,250 tokens or three classify calls of 2,475.
	for call, tokens := range map[ReviewCall]int64{verdictCall: 2 * 6_250, classifyCall: 3 * 2_475} {
		got, err := reviewEstimator(&fakeTotals{}, fakeRates{rateKey("gemini", "flash"): pricedRate}, true).EstimateReview(context.Background(), call, 11)
		if err != nil {
			t.Fatal(err)
		}
		if got.Quality != QualityHeuristic || !got.HasCost || got.InputTokens != tokens {
			t.Errorf("%s: got %+v, want a heuristic price over %d tokens", call.Task, got, tokens)
		}
	}
}

func TestEstimateReviewUnboundLadderSurfacesTokensOnly(t *testing.T) {
	got, err := reviewEstimator(&fakeTotals{}, fakeRates{}, false).EstimateReview(context.Background(), verdictCall, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.HasCost || got.InputTokens != 6_250 {
		t.Fatalf("got %+v, want tokens without a cost", got)
	}
}

func TestEstimateReviewOfNothingIsFree(t *testing.T) {
	totals := &fakeTotals{}
	got, err := reviewEstimator(totals, fakeRates{}, true).EstimateReview(context.Background(), classifyCall, 0)
	if err != nil || got.HasCost || got.InputTokens != 0 || totals.got != nil {
		t.Fatalf("got %+v, %v, want nothing priced and no history read", got, err)
	}
}
