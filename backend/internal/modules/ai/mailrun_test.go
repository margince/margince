// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMailRunAtomicCap(t *testing.T) {
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	run := NewMailRun(101, day, SeedModelRates(day))
	var won atomic.Int32
	var group sync.WaitGroup
	for i := range 20 {
		group.Go(func() {
			key := MailAttemptKey{Digest: string(rune('a' + i)), Stage: "decision"}
			h, ok := run.Reserve(key, providerGeminiDecision, geminiDecisionTwo, 1000, 0)
			if !ok {
				return
			}
			won.Add(1)
			if h.Finish("timeout", Usage{}) {
				t.Error("unknown usage released")
			}
		})
	}
	group.Wait()
	if s := run.Spend(); won.Load() != 1 || s.RemainingMicros != 0 || s.HeldMicros != 101 || s.Unknown != 1 || s.Finishes["timeout"] != 1 {
		t.Fatalf("cap %+v", s)
	}
}

func TestMailRunReconcilesRetry(t *testing.T) {
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	run := NewMailRun(100000, day, SeedModelRates(day))
	key := MailAttemptKey{Digest: "d", Stage: "strong"}
	if _, ok := run.Reserve(key, providerGemini, "unknown", 1000, 200); ok {
		t.Fatal("unpriced route admitted")
	}
	for i, finish := range []string{"length", "accepted"} {
		key.Number = i
		h, ok := run.Reserve(key, providerGemini, geminiHydrogen, 1000, 200)
		if !ok || !h.Finish(finish, Usage{TokensIn: 1000, CachedTokens: 200, TokensOut: 100, ReasoningTokens: 70}) {
			t.Fatal("priced call rejected")
		}
		if _, ok := run.Reserve(key, providerGemini, geminiHydrogen, 1000, 200); ok {
			t.Fatal("duplicate charged")
		}
	}
	if s := run.Spend(); s.RemainingMicros != 96070 || s.KnownMicros != 3930 || s.Retries != 1 || s.CacheReads != 400 || s.Reasoning != 140 || s.Output != 200 {
		t.Fatalf("bad accounting %+v", s)
	}
}
