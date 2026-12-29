// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
)

// The Home review's worst case is admitted as reviewHome admits it. Every
// seeded frontier rate up to $20 per million output tokens and $5 per million
// written to the cache leaves the review at least its output floor.
func TestTheHomeBudgetAdmitsEveryFrontierRateTheSeedPrices(t *testing.T) {
	const outputCeiling, cacheWriteCeiling = 20_000_000, 5_000_000
	budget := runner.HomeReviewSpec().Budget
	checked := 0
	for _, rate := range ai.SeedModelRates(time.Date(2026, 6, 17, 0, 0, 0, 0, time.UTC)) {
		if rate.OutputPerMTokMicroUSD > outputCeiling || rate.CacheWritePerMTokMicroUSD > cacheWriteCeiling || rate.OutputPerMTokMicroUSD < outputCeiling/2 {
			continue
		}
		checked++
		if room := ai.ReviewOutputRoom(rate, runner.HomeBilledInput(budget.MaxSteps), budget.MaxOutputTokens); room < runner.HomeOutputFloor {
			t.Errorf("%s %s leaves %d output tokens, under the floor of %d", rate.Provider, rate.ModelID, room, runner.HomeOutputFloor)
		}
	}
	if checked == 0 {
		t.Fatal("the seed prices no frontier rate, so the budget was checked against nothing")
	}
}
