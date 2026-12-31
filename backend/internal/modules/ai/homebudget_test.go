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
	if none := ReviewOutputRoom(ModelRate{InputPerMTokMicroUSD: 10_000_000, OutputPerMTokMicroUSD: 10_000_000}, 147_456, 16_384); none != 0 {
		t.Errorf("an input that alone passes the ceiling leaves no room, got %d", none)
	}
}

func TestHomeCandidateCanNeverFallBackToAnotherBinding(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Tiers[TierPremium] = ProviderConfig{Provider: providerGemini, Model: geminiHydrogen}
	cfg.TaskLadders = map[Task][]Tier{TaskHomeReview: {TierFrontier, TierPremium}}
	candidate, err := cfg.HomeCandidate(TierFrontier)
	if err != nil || len(candidate.Tiers) != 1 || len(candidate.Ladder(TaskHomeReview)) != 1 || candidate.Tiers[TierFrontier].Provider != ProviderFake {
		t.Fatalf("candidate lost its only approved route: %v", err)
	}
	if len(cfg.Ladder(TaskHomeReview)) != 2 || cfg.Tiers[TierPremium].Model != geminiHydrogen {
		t.Fatal("changed the live fallback")
	}
	for _, binding := range []ProviderConfig{
		{Provider: providerGemini, Model: geminiHydrogen},
		{Provider: providerGemini, Model: geminiHelium, BaseURL: "https://example.invalid"},
		{Provider: providerGemini, Model: geminiHelium, ThinkingLevel: "unmeasured"},
		{Provider: providerGemini, Model: gemini38Flash},
	} {
		cfg.Tiers[TierFrontier] = binding
		if _, err := cfg.HomeCandidate(TierFrontier); err == nil {
			t.Fatalf("admitted %+v", binding)
		}
	}
}
