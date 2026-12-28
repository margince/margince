// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"testing"
	"time"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
)

// A reply task is due no later than the network still takes a reply. A
// WhatsApp message at 09:00 is due by 09:00 the next day, not at its end.
func TestAChatReplyIsDueBeforeTheNetworkStopsTakingReplies(t *testing.T) {
	t.Parallel()
	received := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	policy := connectorsapi.ChatConversationPolicy{DueInDays: 1, Timezone: "UTC"}
	type due struct {
		at    time.Time
		timed bool
	}
	for provider, want := range map[string]due{
		"whatsapp": {received.Add(24 * time.Hour), true},
		"telegram": {received.Add(24 * time.Hour), true},
		// Zalo takes replies for two days, so the plan's own end of tomorrow stands, as a day.
		"zalo_oa": {time.Date(2026, 12, 15, 23, 59, 59, 999999000, time.UTC), false},
	} {
		at, timed, err := ChatConversationDueAt(policy, received, provider)
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if !at.Equal(want.at) || timed != want.timed {
			t.Errorf("%s: due %v (timed %t), want %v (timed %t)", provider, at, timed, want.at, want.timed)
		}
	}
}
