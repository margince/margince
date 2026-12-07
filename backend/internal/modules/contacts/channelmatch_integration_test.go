// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contacts

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestWhatsAppAdoptsAnExistingPhoneContactDespiteADifferentProfileName(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.asChannelConnector()
	incumbent := e.seedContact(e.as(), t, "Anna Customer", nil, []string{"+491701234567"})
	identity := connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "491701234567"}
	for range 2 {
		result, err := e.store.EnsureChannelCounterparty(ctx, e.channelEnsureInput(ctx, t, identity, "Nickname"))
		if err != nil {
			t.Fatal(err)
		}
		if result.ContactCreated || result.ContactID != incumbent {
			t.Fatalf("message routed to %+v, want existing contact %s", result, incumbent)
		}
	}
	if count := e.countInWorkspace(ctx, t, `SELECT count(*) FROM contact_channel_identity WHERE contact_id=$1 AND provider='whatsapp' AND archived_at IS NULL`, incumbent); count != 1 {
		t.Fatalf("live WhatsApp bindings = %d, want 1", count)
	}
}

func TestWhatsAppPhoneMatchingWaitsForAConcurrentCustomerCreate(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.asChannelConnector()
	const phone = "+491701234568"
	input := e.channelEnsureInput(ctx, t, connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "491701234568"}, "Different nickname")
	held := e.holdCreate(t, "Anna Customer", "", phone)
	var result EnsureChannelCounterpartyResult
	done := inBackground(func() error {
		var err error
		result, err = e.store.EnsureChannelCounterparty(ctx, input)
		return err
	})
	if finished, err := e.waitForWaitersOrDone(t, held, 1, done); finished {
		t.Fatalf("capture did not wait for the customer's phone: %v", err)
	}
	held.finish(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if result.ContactCreated {
		t.Fatal("capture created a duplicate instead of adopting the committed customer")
	}
	if count := e.countInWorkspace(ctx, t, `SELECT count(*) FROM contact_phone WHERE phone=$1 AND contact_id=$2`, phone, result.ContactID); count != 1 {
		t.Fatal("capture did not resolve the customer's phone contact")
	}
}

func TestWhatsAppDoesNotChooseAnOwnerOfASharedPhone(t *testing.T) {
	t.Parallel()
	e := setupDedupe(t)
	ctx := e.asChannelConnector()
	a := e.seedContact(e.as(), t, "Anna Customer", nil, []string{"+491701234569"})
	b := e.seedContact(e.as(), t, "Bea Customer", nil, []string{"+491701234569"})
	result, err := e.store.EnsureChannelCounterparty(ctx, e.channelEnsureInput(ctx, t, connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "491701234569"}, "Unknown author"))
	if err != nil {
		t.Fatal(err)
	}
	if !result.ContactCreated || result.ContactID == a || result.ContactID == b {
		t.Fatalf("shared number chose an incumbent: %+v", result)
	}
	if !result.DedupeRecorded {
		t.Fatal("shared number did not raise identity review")
	}
}
