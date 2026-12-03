// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package meetingbrief

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// The lead is the attendee at the deal's company, else the external organiser,
// else the first by name; whoever leads goes first and the rest keep their order.
func TestTheLeadIsTheDealsCompanyThenTheOrganiserThenTheFirstName(t *testing.T) {
	referrer, organiser, buyer, other := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	room := func(atDeal, organises ids.UUID) []attendeeRow {
		out := []attendeeRow{{ContactID: referrer}, {ContactID: organiser}, {ContactID: buyer}, {ContactID: other}}
		for i := range out {
			out[i].AtDealCompany = out[i].ContactID == atDeal
			out[i].Organizer = out[i].ContactID == organises
		}
		return out
	}
	for name, c := range map[string]struct {
		room []attendeeRow
		want []ids.UUID
	}{
		"the deal's company wins over the organiser": {room(buyer, organiser), []ids.UUID{buyer, referrer, organiser, other}},
		"the organiser wins over the first name":     {room(ids.Nil, organiser), []ids.UUID{organiser, referrer, buyer, other}},
		"the first name is the last resort":          {room(ids.Nil, ids.Nil), []ids.UUID{referrer, organiser, buyer, other}},
	} {
		got := leadFirst(c.room)
		for i, want := range c.want {
			if got[i].ContactID != want {
				t.Errorf("%s: position %d is %v, want %v", name, i, got[i].ContactID, want)
			}
		}
		if lead, ok := (meeting{Attendees: got}).lead(); !ok || lead.ContactID != c.want[0] {
			t.Errorf("%s: lead() = %v, want %v", name, lead.ContactID, c.want[0])
		}
	}
	if got := leadFirst(nil); len(got) != 0 {
		t.Errorf("an empty room has a lead: %+v", got)
	}
}
