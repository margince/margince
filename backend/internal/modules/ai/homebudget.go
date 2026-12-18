// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"errors"
	"fmt"
)

// AdmitHomeReview checks the whole loop against both token and cost limits.
// It returns the output the run may write: want, lowered until the worst case
// fits the cost ceiling on every bound route. Less than least is refused.
func (r *Router) AdmitHomeReview(ctx context.Context, rates *RateStore, running int64, input, least, want int) (int, error) {
	room := want
	if !r.ServesOnlyFake() {
		ladder := r.BoundLadder(TaskHomeReview)
		if len(ladder) == 0 {
			return 0, errors.New("no priced Home reviewer configured")
		}
		var err error
		room, err = LadderOutputRoom(ladder, func(route ModelRef) (*ModelRate, error) {
			return rates.RateFor(ctx, route.Provider, route.Model, r.now())
		}, input, want)
		if err != nil {
			return 0, err
		}
		if room < least {
			return 0, errors.New("the review exceeds its cost ceiling")
		}
	}
	limit, err := r.budget.MonthlyTokenBudget(ctx)
	if err != nil {
		return 0, err
	}
	spent, err := r.meter.MonthTokens(ctx)
	if err != nil {
		return 0, err
	}
	return room, admitReviewTokens(limit-spent, running, int64(input+room))
}

func admitReviewTokens(available, running, tokens int64) error {
	if tokens <= 0 || running < 1 || running > available/tokens {
		return ErrBudgetDeferred
	}
	return nil
}

// reviewCeilingMicroUSD is the most one Home review may cost in the worst case.
const reviewCeilingMicroUSD = 1_000_000

// AdmitReviewRate refuses a Home review whose worst case costs more than one
// US dollar on this rate.
func AdmitReviewRate(rate ModelRate, input, output int) error {
	if reviewCost(rate, input, output) > reviewCeilingMicroUSD {
		return errors.New("the review exceeds its cost ceiling")
	}
	return nil
}

// LadderOutputRoom is the output every route of a ladder can pay for: the
// least ReviewOutputRoom among them. A route with no rate is an error.
func LadderOutputRoom(ladder []ModelRef, rateOf func(ModelRef) (*ModelRate, error), input, want int) (int, error) {
	room := want
	for _, route := range ladder {
		rate, err := rateOf(route)
		if err != nil {
			return 0, err
		}
		if rate == nil {
			return 0, fmt.Errorf("missing Home review rate for %s", route.Model)
		}
		room = min(room, ReviewOutputRoom(*rate, input, want))
	}
	return room, nil
}

// ReviewOutputRoom is the most output, up to want, that keeps a Home review's
// worst case within the ceiling on this rate. It is 0 when the input alone
// does not fit.
func ReviewOutputRoom(rate ModelRate, input, want int) int {
	// The output is priced in the band the input selects, as reviewCost bills it.
	rate = rate.forPrompt(input)
	left := reviewCeilingMicroUSD - reviewCost(rate, input, 0)
	if left < 0 {
		return 0
	}
	if rate.OutputPerMTokMicroUSD <= 0 {
		return want
	}
	return int(min(int64(want), left*1_000_000/rate.OutputPerMTokMicroUSD))
}

// reviewCost charges every input at the highest applicable cache rate. The
// ceiling bounds admission for the whole loop, not a forecast of the usual cost.
func reviewCost(rate ModelRate, input, output int) int64 {
	rate = rate.forPrompt(input)
	rate.InputPerMTokMicroUSD = max(rate.InputPerMTokMicroUSD, rate.CacheReadPerMTokMicroUSD, rate.CacheWritePerMTokMicroUSD)
	return PriceCall(Usage{TokensIn: input, TokensOut: output}, rate)
}
