// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"errors"
	"fmt"
)

// AdmitHomeReview checks the whole loop against both token and cost limits.
func (r *Router) AdmitHomeReview(ctx context.Context, rates *RateStore, running int64, input, output int) error {
	limit, err := r.budget.MonthlyTokenBudget(ctx)
	if err != nil {
		return err
	}
	spent, err := r.meter.MonthTokens(ctx)
	if err != nil {
		return err
	}
	if err := admitReviewTokens(limit-spent, running, int64(input+output)); err != nil {
		return err
	}
	if r.ServesOnlyFake() {
		return nil
	}
	ladder := r.BoundLadder(TaskHomeReview)
	if len(ladder) == 0 {
		return errors.New("no priced Home reviewer configured")
	}
	for _, route := range ladder {
		rate, err := rates.RateFor(ctx, route.Provider, route.Model, r.now())
		if err != nil {
			return err
		}
		if rate == nil {
			return fmt.Errorf("missing Home review rate for %s", route.Model)
		}
		if err := AdmitReviewRate(*rate, input, output); err != nil {
			return err
		}
	}
	return nil
}

func admitReviewTokens(available, running, tokens int64) error {
	if tokens <= 0 || running < 1 || running > available/tokens {
		return ErrBudgetDeferred
	}
	return nil
}

// AdmitReviewRate refuses a Home review whose worst case costs more than one
// US dollar on this rate.
func AdmitReviewRate(rate ModelRate, input, output int) error {
	// Charge every input at the highest applicable cache rate. The ceiling
	// bounds admission for the whole loop, not a forecast of the usual cost.
	const maxMicroUSD = 1_000_000
	rate = rate.forPrompt(input)
	rate.InputPerMTokMicroUSD = max(rate.InputPerMTokMicroUSD, rate.CacheReadPerMTokMicroUSD, rate.CacheWritePerMTokMicroUSD)
	if PriceCall(Usage{TokensIn: input, TokensOut: output}, rate) > maxMicroUSD {
		return errors.New("the review exceeds its cost ceiling")
	}
	return nil
}
