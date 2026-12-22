// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

type heardGuestChanges struct{ heard []GuestBookingChange }

func (h *heardGuestChanges) GuestBookingTx(_ context.Context, _ pgx.Tx, change GuestBookingChange) error {
	h.heard = append(h.heard, change)
	return nil
}

func actingAs(id string) context.Context {
	return principal.WithActor(context.Background(), principal.Principal{Type: principal.PrincipalSystem, ID: id})
}

func bookedByAGuest() invitationRow {
	return invitationRow{
		ID: ids.NewV7(), Host: ids.From[ids.UserKind](ids.NewV7()), Version: 3, Team: []ids.UUID{ids.NewV7()},
		Appointment: connector.CalendarAppointment{
			Subject: "Intro call", Start: time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC),
			Roster: []connector.CalendarAttendee{{Address: "ada@example.com", Basis: connector.AttendeeContact, ID: ids.NewV7(), Name: "Ada"}},
		},
	}
}

func TestAGuestChangeTellsTheHostAndTeamWhatTheGuestDid(t *testing.T) {
	t.Parallel()
	heard := &heardGuestChanges{}
	store := (&Store{}).WithGuestBookingNotice(heard)
	row := bookedByAGuest()

	if err := store.tellOfGuestChange(actingAs(publicBookingActor), nil, row, GuestMoved, connector.CalendarAppointment{Start: row.Appointment.Start.Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}

	if len(heard.heard) != 1 {
		t.Fatalf("heard %d changes, want 1", len(heard.heard))
	}
	got := heard.heard[0]
	if !got.PreviousStart.Equal(row.Appointment.Start.Add(-time.Hour)) || got.Change != GuestMoved || got.Meeting != row.ID || got.Version != 3 || got.Host != row.Host {
		t.Errorf("the change names %+v, want the moved meeting at its new version for its host", got)
	}
	if len(got.Team) != 1 || got.Team[0] != row.Team[0] {
		t.Errorf("the change names team %v, want %v", got.Team, row.Team)
	}
	if got.Guest.Name != "Ada" || !got.Start.Equal(row.Appointment.Start) || got.Subject != "Intro call" {
		t.Errorf("the change names guest %q at %v for %q, want Ada at the booked start", got.Guest.Name, got.Start, got.Subject)
	}
}

func TestTheHostsOwnChangeTellsNobody(t *testing.T) {
	t.Parallel()
	heard := &heardGuestChanges{}
	store := (&Store{}).WithGuestBookingNotice(heard)

	if err := store.tellOfGuestChange(actingAs("user:host"), nil, bookedByAGuest(), GuestCanceled, connector.CalendarAppointment{}); err != nil {
		t.Fatal(err)
	}

	if len(heard.heard) != 0 {
		t.Errorf("the host's own cancel raised %d notices, want none: they made the change", len(heard.heard))
	}
}

func TestOnlyAMoveOrACancelIsAGuestChange(t *testing.T) {
	t.Parallel()
	for action, want := range map[crmcontracts.MeetingInvitationChangeAction]string{
		crmcontracts.MeetingInvitationChangeActionReschedule: GuestMoved,
		crmcontracts.MeetingInvitationChangeActionCancel:     GuestCanceled,
		crmcontracts.MeetingInvitationChangeActionRetry:      "",
	} {
		if got := guestChangeOf(action); got != want {
			t.Errorf("guestChangeOf(%q) = %q, want %q", action, got, want)
		}
	}
}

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
		{
			"on a contact",
			connector.CalendarAppointment{Attendees: []string{"ada@example.test"}, ContactID: contact},
			connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeContact, ID: contact},
			true,
		},
		{
			"on a lead",
			connector.CalendarAppointment{Attendees: []string{"ada@example.test"}, LeadID: lead},
			connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeLead, ID: lead},
			true,
		},
		{
			"on no record",
			connector.CalendarAppointment{Attendees: []string{"ada@example.test"}},
			connector.CalendarAttendee{Address: "ada@example.test", Basis: connector.AttendeeHostNamed},
			true,
		},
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
