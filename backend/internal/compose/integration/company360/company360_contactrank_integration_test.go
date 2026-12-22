// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package company360

import (
	"fmt"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The contacts section carries 25 of an account's contacts, and which 25 is a
// product decision the roster read does not make: it returns them ordered by
// contact id, which is arbitrary as a reading order. Cutting that order keeps
// the first 25 ids rather than the 25 contacts worth looking at.
//
// The fixture puts the ONLY contact who has written in — waiting on our reply
// — at the end of the id order, which is where the old cut dropped them. A
// reader opening the account then saw twenty-five untried strangers, no way
// in, and a has_more flag that truthfully reported more contacts while saying
// nothing about the one that mattered. Contact ids are UUIDv7 and therefore
// ascend in creation order, so seeding that contact last is what places them
// outside the old cut.
func TestCompany360RanksContactsBeforeTruncatingTheSection(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	ctx := e.Admin()

	owner := testworkspace.OwnerConn(t)
	company := e.SeedCompany(t, "Brandt GmbH", nil)

	const contacts = 30
	var waiting ids.UUID
	for i := range contacts {
		contact := e.SeedContact(t, fmt.Sprintf("Contact %02d", i), nil)
		employ(t, e, contact, company, "Fleet")
		waiting = contact
	}

	// One inbound message: the single fact that separates a way in from a
	// roster. It lands inside the 90-day window ending at the pinned clock.
	mail := recordfixture.AccountMailDirectedAt(t, owner, e.WS, "Re: your proposal",
		"inbound", company360Clock.AddDate(0, 0, -3))
	recordfixture.LinkActivity(t, owner, mail, "contact", waiting)
	// Named as its sender, as capture does: their own message is what makes
	// the contact the one we owe.
	recordfixture.LinkActivitySender(t, owner, mail, waiting)

	view, err := company360Service(e).Assemble(ctx, ids.CompanyID{UUID: company})
	if err != nil {
		t.Fatalf("assembling the 360: %v", err)
	}
	if view.Contacts == nil {
		t.Fatal("the contacts section is absent for a caller who may read it")
	}
	rows := view.Contacts.Data
	if len(rows) != 25 {
		t.Fatalf("the section carried %d contacts, want the 25-row cut", len(rows))
	}
	if !view.Contacts.Page.HasMore {
		t.Fatal("a 30-contact account must report has_more on a 25-row section")
	}

	// The one waiting on a reply leads, because answering them is the move
	// already owed.
	if got := ids.UUID(rows[0].ContactId); got != waiting {
		t.Fatalf("the section opens on %s; the contact waiting on a reply is %s and must lead",
			got, waiting)
	}
}
