// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import (
	"context"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// ReviewCall is the shape of one model call of a reviewed re-run, given by the
// code that makes the call. The lengths are its limits, in characters.
type ReviewCall struct {
	Task         ai.Task
	BatchSize    int
	SystemChars  int
	MessageChars int
	AnswerTokens int // one message's part of the answer
}

// floor is one full call's tokens when no ai_call history exists to measure.
func (c ReviewCall) floor() ai.Usage {
	return ai.Usage{
		TokensIn:  (c.SystemChars + c.BatchSize*c.MessageChars) / charsPerToken,
		TokensOut: c.BatchSize * c.AnswerTokens,
	}
}

// EstimateReview prices a review that asks the model about messages pieces of
// mail, with the same history and rates as a history import. It prices calls,
// because a batch rides in one call.
func (e *Estimator) EstimateReview(ctx context.Context, call ReviewCall, messages int64) (BackfillCost, error) {
	out := BackfillCost{Currency: currencyUSD, Quality: QualityObserved}
	if messages <= 0 {
		return out, nil
	}
	today, batch := e.clock.Now(), int64(call.BatchSize)
	calls := (messages + batch - 1) / batch
	slices, err := e.totals.ServedTaskTotals(ctx, []ai.Task{call.Task}, today.Add(-estimateWindow))
	if err != nil {
		return BackfillCost{}, err
	}
	var heuristic bool
	if denom := sumCompletedCalls(slices); denom > 0 {
		out.CostMinor, out.InputTokens, out.HasCost, heuristic, err = e.priceObserved(ctx, call.Task, slices, calls, denom, today)
	} else {
		heuristic = true
		out.CostMinor, out.InputTokens, out.HasCost, err = e.priceFloorOf(ctx, call.Task, call.floor(), calls, today)
	}
	if err != nil {
		return BackfillCost{}, err
	}
	out.CostMinor /= microsPerMinor
	if heuristic {
		out.Quality = QualityHeuristic
	}
	return out, nil
}
