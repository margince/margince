// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package costestimate

import (
	"context"

	"github.com/margince/margince/backend/internal/modules/ai"
)

// The owed-verdict call shape is copied from compose/owedclassify.go, for the
// reason floor.go gives. A call holds ten messages. Each is cut to its body
// limit and may carry a prior message of ours as context.
const (
	owedBatchSize       = 10
	owedBodyChars       = 1500
	owedPriorBodyChars  = 600
	owedSystemTokens    = 200 // the verdict prompt and schema, once per call
	owedVerdictOutToken = 12  // one closed-vocabulary verdict per message
)

// owedCallFloor is one call's tokens when no ai_call history exists to measure.
var owedCallFloor = ai.Usage{
	TokensIn:  owedSystemTokens + owedBatchSize*(owedBodyChars+owedPriorBodyChars)/charsPerToken,
	TokensOut: owedBatchSize * owedVerdictOutToken,
}

// EstimateOwedVerdicts prices a review that asks the model about messages
// pieces of mail, with the same history, rates and floor as a history import.
// It prices calls, not messages: ten messages ride in one call. Messages the
// review never sends to the model make this an upper bound.
func (e *Estimator) EstimateOwedVerdicts(ctx context.Context, messages int64) (BackfillCost, error) {
	out := BackfillCost{Currency: currencyUSD, Quality: QualityObserved}
	if messages <= 0 {
		return out, nil
	}
	today := e.clock.Now()
	calls := (messages + owedBatchSize - 1) / owedBatchSize
	task := ai.TaskOwedVerdict
	slices, err := e.totals.ServedTaskTotals(ctx, []ai.Task{task}, today.Add(-estimateWindow))
	if err != nil {
		return BackfillCost{}, err
	}
	var heuristic bool
	if denom := sumCompletedCalls(slices); denom > 0 {
		out.CostMinor, out.InputTokens, out.HasCost, heuristic, err = e.priceObserved(ctx, task, slices, calls, denom, today)
	} else {
		heuristic = true
		out.CostMinor, out.InputTokens, out.HasCost, err = e.priceFloorOf(ctx, task, owedCallFloor, calls, today)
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
