// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// Mail with a contact seated on a deal shows the deal is alive, even mail filed
// on no deal. That happens when the contact sits on two open deals. The deal's
// own clock stays where it was; only the quiet rules read the seat.

import (
	"testing"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// seat puts who on the deal's buying committee.
func (f clockFixture) seat(t *testing.T, who, deal ids.UUID) {
	t.Helper()
	contactID, dealID := ids.From[ids.ContactKind](who), ids.From[ids.DealKind](deal)
	if _, err := f.e.Contacts.CreateRelationship(f.e.Admin(), contacts.CreateRelationshipInput{
		Kind: "deal_stakeholder", ContactID: &contactID, DealID: &dealID, Source: "manual",
	}); err != nil {
		t.Fatalf("seating a contact on a deal: %v", err)
	}
}

func TestMailWithASeatKeepsBothOfItsDealsOffStalled(t *testing.T) {
	t.Parallel()
	f := newClockFixture(t)
	buyer := f.e.SeedContact(t, "Sonia Buyer", nil)
	setup, frontEnd := f.idleDeal(t, "Platform setup", 70), f.idleDeal(t, "Front end", 70)
	f.seat(t, buyer, setup)
	f.seat(t, buyer, frontEnd)

	f.logOn(t, "email", onRecord("contact", buyer), f.now.AddDate(0, 0, -1))
	for name, deal := range map[string]ids.UUID{"platform setup": setup, "front end": frontEnd} {
		if single, listed := f.stalled(t, deal); single || listed {
			t.Errorf("%s, its seat mailed yesterday: single read stalled %v, stalled list holds it %v; want neither", name, single, listed)
		}
	}
	if f.e.WsCount(t, `SELECT count(*) FROM deal WHERE id = $1 AND last_activity_at > now() - interval '60 days'`, setup) != 0 {
		t.Fatal("the mail moved the deal's own clock, so this test no longer reaches the seat rule")
	}
}

func TestMailJudgedUnrelatedOrWithNoSeatLeavesADealStalled(t *testing.T) {
	t.Parallel()
	f := newClockFixture(t)
	seated, bystander := f.e.SeedContact(t, "Seated Buyer", nil), f.e.SeedContact(t, "Bystander", nil)
	judged, unseated := f.idleDeal(t, "Judged unrelated", 70), f.idleDeal(t, "Nobody seated", 70)
	f.seat(t, seated, judged)

	mail := f.logOn(t, "email", onRecord("contact", seated), f.now.AddDate(0, 0, -1))
	f.e.WsExec(t, `INSERT INTO activity_link (activity_id, entity_type, deal_id, deal_relevance, relevance_source)
		VALUES ($1, 'deal', $2, 'unrelated', 'human')`, mail, judged)
	f.logOn(t, "email", onRecord("contact", bystander), f.now.AddDate(0, 0, -1))

	for name, deal := range map[string]ids.UUID{"mail judged unrelated": judged, "mail with no seat": unseated} {
		if single, listed := f.stalled(t, deal); !single || !listed {
			t.Errorf("%s: single read stalled %v, stalled list holds it %v; want both", name, single, listed)
		}
	}
}
