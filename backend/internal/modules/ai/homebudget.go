// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"context"
	"errors"
	"fmt"
)

// AdmitHomeReview trades the optional second read for enough room to retry
// on costly routes. Admission and execution use the same reduced step count.
func (r *Router) AdmitHomeReview(ctx context.Context, rates *RateStore, running int64, perStep, steps, least, want int) (int, int, error) {
	var prices []ModelRate
	if !r.ServesOnlyFake() {
		ladder := r.BoundLadder(TaskHomeReview)
		if len(ladder) == 0 {
			return 0, 0, errors.New("no priced Home reviewer configured")
		}
		for _, route := range ladder {
			rate, err := rates.RateFor(ctx, route.Provider, route.Model, r.now())
			if err != nil {
				return 0, 0, err
			}
			if rate == nil {
				return 0, 0, fmt.Errorf("missing Home review rate for %s", route.Model)
			}
			prices = append(prices, *rate)
		}
	}
	steps, room := reviewRoom(prices, perStep, steps, least, want)
	if room < least {
		return 0, 0, errors.New("the review exceeds its cost ceiling")
	}
	limit, err := r.budget.MonthlyTokenBudget(ctx)
	if err != nil {
		return 0, 0, err
	}
	spent, err := r.meter.MonthTokens(ctx)
	if err != nil {
		return 0, 0, err
	}
	return steps, room, admitReviewTokens(limit-spent, running, int64(perStep*steps+room))
}

func reviewRoom(prices []ModelRate, perStep, steps, least, want int) (int, int) {
	for {
		room := want
		for _, price := range prices {
			room = min(room, ReviewOutputRoom(price, perStep*steps, want))
		}
		if steps <= 2 || room >= 2*least {
			return steps, room
		}
		steps--
	}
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

// ReviewOutputRoom is the most output, up to want, that keeps a Home review's
// worst case within the ceiling on this rate. It is 0 when the input alone
// does not fit.
func ReviewOutputRoom(rate ModelRate, input, want int) int {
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

// HomeCandidate leaves the live router untouched. A pin alone can still be
// demoted by a spending limit, so the isolated router binds no other tier.
func (cfg RoutingConfig) HomeCandidate(tier Tier) (RoutingConfig, error) {
	binding, ok := cfg.Tiers[tier]
	if !ok || !cfg.ServesTier(TaskHomeReview, tier) {
		return RoutingConfig{}, errors.New("the comparison needs a Home tier served without remapping")
	}
	if binding.Provider != ProviderFake {
		grade := CertificationFor(TaskHomeReview, binding, cfg.Profile)
		if binding.Provider != providerGemini || binding.Model != geminiHelium || binding.BaseURL != "" || cfg.Providers[binding.Provider].BaseURL != "" || grade.Grade != CertGradeReady || grade.RecheckPending {
			return RoutingConfig{}, errors.New("the comparison needs a current Home qualification for Gemini Helium on its own endpoint")
		}
	}
	cfg.Tiers = map[Tier]ProviderConfig{tier: binding}
	cfg.TaskLadders = map[Task][]Tier{TaskHomeReview: {tier}}
	cfg.Decisions, cfg.PremiumDecisions, cfg.TaskDecisions = nil, nil, nil
	return cfg, nil
}

// HomeReservationFits applies the ordinary review ceiling even in an isolated trial.
func HomeReservationFits(reservation, remaining int64) bool {
	return reservation >= 0 && reservation <= min(remaining, reviewCeilingMicroUSD)
}
