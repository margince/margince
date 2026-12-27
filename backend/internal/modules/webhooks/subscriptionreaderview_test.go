// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestTargetOriginKeepsOnlySchemeAndHost(t *testing.T) {
	for target, want := range map[string]string{
		"https://hooks.example.com/services/T0/B0/stands-in-for-a-token?x=1#f": "https://hooks.example.com",
		"https://user:pass@receiver.example:8443/hook":                         "https://receiver.example:8443",
		"https://receiver.example":                                             "https://receiver.example",
		"not a url":                                                            "",
		"":                                                                     "",
	} {
		if got := targetOrigin(target); got != want {
			t.Errorf("targetOrigin(%q) = %q, want %q", target, got, want)
		}
	}
}

func TestADeliveryFailureQuotesTheAddressOnlyToWhoCanManageIt(t *testing.T) {
	stored := requestFailedPrefix + `Post "https://hooks.example.com/services/stands-in-for-a-token": EOF`
	as := func(grant principal.ObjectGrant) context.Context {
		return principal.WithActor(context.Background(), principal.Principal{
			Type: principal.PrincipalHuman, ID: "human:x", UserID: ids.NewV7(), SeatType: principal.SeatFull,
			Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{rbacObject: grant}},
		})
	}
	reader := deliveryForReader(as(principal.ObjectGrant{Read: true}), Delivery{LastError: &stored})
	if *reader.LastError != "request failed" {
		t.Errorf("reader sees %q, want the failure without its detail", *reader.LastError)
	}
	manager := deliveryForReader(as(principal.ObjectGrant{Read: true, Update: true}), Delivery{LastError: &stored})
	if *manager.LastError != stored {
		t.Errorf("manager sees %q, want the stored failure whole", *manager.LastError)
	}
}
