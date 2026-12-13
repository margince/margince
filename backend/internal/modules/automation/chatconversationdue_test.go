// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package automation

import (
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

// A reply task is due no later than the network still takes a reply. A
// WhatsApp message at 09:00 is due by 09:00 the next day, not at its end.
func TestAChatReplyIsDueBeforeTheNetworkStopsTakingReplies(t *testing.T) {
	t.Parallel()
	received := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	policy := crmcontracts.ChatConversationPolicy{DueInDays: 1, Timezone: "UTC"}
	for provider, want := range map[string]time.Time{
		"whatsapp": received.Add(24 * time.Hour),
		"telegram": received.Add(24 * time.Hour),
		// Zalo takes replies for two days, so the plan's own end of tomorrow stands.
		"zalo_oa": time.Date(2026, 12, 15, 23, 59, 59, 999999000, time.UTC),
	} {
		due, err := ChatConversationDueAt(policy, received, provider)
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if !due.Equal(want) {
			t.Errorf("%s: due %v, want %v", provider, due, want)
		}
	}
}
