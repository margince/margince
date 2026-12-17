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
	if err := AdmitReviewRate(rate, 1_000_000, 0); err != nil {
		t.Fatal(err)
	}
	rate.CacheWritePerMTokMicroUSD = rate.InputPerMTokMicroUSD + 1
	if err := AdmitReviewRate(rate, 1_000_000, 0); err == nil {
		t.Fatal("cache creation exceeded the reservation")
	}
}

// The room a rate leaves is the most output whose worst case still fits.
func TestAReviewIsGivenTheMostOutputItsRateCanPay(t *testing.T) {
	rate := ModelRate{InputPerMTokMicroUSD: 4_000_000, CacheWritePerMTokMicroUSD: 5_000_000, OutputPerMTokMicroUSD: 20_000_000}
	room := ReviewOutputRoom(rate, 147_456, 16_384)
	if room >= 16_384 || AdmitReviewRate(rate, 147_456, room) != nil || AdmitReviewRate(rate, 147_456, room+1) == nil {
		t.Fatalf("a room of %d is not the most the ceiling pays for", room)
	}
	if cheap := ReviewOutputRoom(ModelRate{InputPerMTokMicroUSD: 2_000_000, OutputPerMTokMicroUSD: 10_000_000}, 147_456, 16_384); cheap != 16_384 {
		t.Errorf("a cheaper rate must keep the whole budget, got %d", cheap)
	}
	long := ModelRate{InputPerMTokMicroUSD: 1_000_000, OutputPerMTokMicroUSD: 5_000_000, LongContext: &ContextBand{
		AboveTokens: 100_000, InputPerMTokMicroUSD: 2_000_000, OutputPerMTokMicroUSD: 60_000_000,
	}}
	if room := ReviewOutputRoom(long, 147_456, 16_384); AdmitReviewRate(long, 147_456, room) != nil {
		t.Errorf("a room of %d priced at the base band passes the ceiling in the long band", room)
	}
	if none := ReviewOutputRoom(ModelRate{InputPerMTokMicroUSD: 10_000_000, OutputPerMTokMicroUSD: 10_000_000}, 147_456, 16_384); none != 0 {
		t.Errorf("an input that alone passes the ceiling leaves no room, got %d", none)
	}
}
