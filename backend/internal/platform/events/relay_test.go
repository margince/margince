// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package events

import (
	"testing"
	"time"
)

func TestRelaySlowsOnlyWhileEmpty(t *testing.T) {
	relay := NewRelay(nil, nil, nil)
	delay := relay.interval
	for _, ms := range []time.Duration{400, 800, 1600, 2000, 2000} {
		delay = relay.pollDelay(delay, 0)
		if delay != ms*time.Millisecond {
			t.Fatalf("empty outbox delay %s, want %d ms", delay, ms)
		}
	}
	for _, n := range []int{1, relay.batchSize} {
		if got := relay.pollDelay(delay, n); got != 200*time.Millisecond {
			t.Errorf("after publishing %d, got %s", n, got)
		}
	}
}
