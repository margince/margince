// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package comms

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A reply sent as a WhatsApp number or a Zalo OA goes out on the account's own
// token. The bot transports do not decide it; a bot reply on that provider parks.
func TestABusinessAccountReplyIsNotRefusedForTheBotTransports(t *testing.T) {
	recipient := "491701234567"
	account := ids.NewV7()

	d, store := gateHarness(t)
	business := Delivery{ID: ids.NewV7(), Provider: "whatsapp", ChannelUserID: &recipient, ConnectionID: &account}
	if outcome, _, err := d.gateSendAuthority(context.Background(), business, nil); err != nil || outcome != outcomeUndecided {
		t.Fatalf("a business account reply → %v %v, want it left to the next gate", outcome, err)
	}
	if store.parked != "" {
		t.Fatalf("a business account reply parked with %q", store.parked)
	}

	bot := Delivery{ID: ids.NewV7(), Provider: "whatsapp", ChannelUserID: &recipient}
	if outcome, _, _ := d.gateSendAuthority(context.Background(), bot, nil); outcome == outcomeUndecided {
		t.Fatal("a bot reply on a provider no bot sends on was let through")
	}
	if store.parked == "" {
		t.Fatal("a bot reply on a provider no bot sends on was not parked with its reason")
	}
}
