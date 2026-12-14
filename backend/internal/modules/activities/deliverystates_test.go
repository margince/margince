// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
)

// A chat bounce carries Margince's own sentence, so its code is read from it. A
// mail bounce carries the remote server's words, which may hold any phrase, so
// it reads as bounced whatever they say.
func TestABounceReadsItsCodeOnlyFromAChatReason(t *testing.T) {
	bounced := time.Date(2026, 12, 11, 9, 7, 0, 0, time.UTC)
	refusal := "the messaging provider will not deliver to this recipient"
	unknown := "550 5.1.1 user unknown"
	for name, tc := range map[string]struct {
		state DeliveryState
		want  string
	}{
		"chat refusal":     {DeliveryState{Chat: true, BouncedAt: &bounced, BounceReason: &refusal}, deliveryreason.RecipientRefused},
		"chat, no phrase":  {DeliveryState{Chat: true, BouncedAt: &bounced, BounceReason: &unknown}, deliveryreason.Bounced},
		"chat, no reason":  {DeliveryState{Chat: true, BouncedAt: &bounced}, deliveryreason.Bounced},
		"mail, any phrase": {DeliveryState{BouncedAt: &bounced, BounceReason: &refusal}, deliveryreason.Bounced},
	} {
		t.Run(name, func(t *testing.T) {
			got := contractDelivery(tc.state, true)
			if got == nil || got.ReasonCode == nil || *got.ReasonCode != tc.want {
				t.Errorf("reason code = %v, want %s", got, tc.want)
			}
		})
	}
}
