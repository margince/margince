// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package inquiries

import (
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
)

// A reply task is due no later than the network still takes a reply: a
// WhatsApp message at 09:00 is due by 09:00 the next day, not at that day's end.
func TestAChatReplyIsDueBeforeTheNetworkStopsTakingReplies(t *testing.T) {
	received := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	policy := crmcontracts.ChatConversationPolicy{DueInDays: 1, Timezone: "UTC"}
	for provider, want := range map[string]time.Time{
		"whatsapp": received.Add(24 * time.Hour),
		"telegram": received.Add(24 * time.Hour),
		// Zalo takes replies for two days, so the plan's own end of tomorrow stands.
		"zalo_oa": time.Date(2026, 12, 15, 23, 59, 59, 999999000, time.UTC),
	} {
		due, err := chatReplyDue(policy, activities.BusinessReply{ReceivedAt: received, Provider: provider})
		if err != nil {
			t.Fatalf("%s: %v", provider, err)
		}
		if !due.Equal(want) {
			t.Errorf("%s: due %v, want %v", provider, due, want)
		}
	}
}
