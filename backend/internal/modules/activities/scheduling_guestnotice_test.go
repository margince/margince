// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

func TestTheBookerIsTheRostersFirstEntryOrTheOneInviteeOfAnOlderAppointment(t *testing.T) {
	t.Parallel()
	contact, lead := ids.NewV7(), ids.NewV7()
	rostered := connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeLead, ID: lead, Name: "Ada"}
	cases := []struct {
		name        string
		appointment connector.CalendarAppointment
		want        connector.CalendarAttendee
		known       bool
	}{
		{"rostered", connector.CalendarAppointment{Roster: []connector.CalendarAttendee{rostered}, Attendees: []string{"other@example.test"}}, rostered, true},
		{"on a contact", connector.CalendarAppointment{Attendees: []string{"ada@example.test"}, ContactID: contact},
			connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeContact, ID: contact}, true},
		{"on a lead", connector.CalendarAppointment{Attendees: []string{"ada@example.test"}, LeadID: lead},
			connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeLead, ID: lead}, true},
		{"on no record", connector.CalendarAppointment{Attendees: []string{"ada@example.test"}},
			connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeHostNamed}, true},
		{"with nobody", connector.CalendarAppointment{}, connector.CalendarAttendee{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, known := bookerOf(tc.appointment)
			if known != tc.known || got.Address != tc.want.Address || got.Basis != tc.want.Basis || got.ID != tc.want.ID || got.Name != tc.want.Name {
				t.Errorf("bookerOf = %+v, %v; want %+v, %v", got, known, tc.want, tc.known)
			}
		})
	}
}
