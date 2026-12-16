// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"testing"
)

func TestHomeReservesThroughTheFinalTurn(t *testing.T) {
	if err := admitReviewTokens(100, 2, 50); err != nil {
		t.Fatal(err)
	}
	if err := admitReviewTokens(99, 2, 50); !errors.Is(err, ErrBudgetDeferred) {
		t.Fatal("overlapping runs exceeded the balance")
	}
	rate := ModelRate{InputPerMTokMicroUSD: 1_000_000}
	if err := admitReviewRate(rate, 1_000_000, 0); err != nil {
		t.Fatal(err)
	}
	rate.CacheWritePerMTokMicroUSD = rate.InputPerMTokMicroUSD + 1
	if err := admitReviewRate(rate, 1_000_000, 0); err == nil {
		t.Fatal("cache creation exceeded the reservation")
	}
}
