// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// The changes a guest makes on a booking page. Each is one notice per member
// whose time the meeting holds.
const (
	GuestBooked   = "booked"
	GuestMoved    = "moved"
	GuestCanceled = "canceled"
)

// GuestBookingNotice tells the host, and each colleague a team link put on the
// meeting, what a guest did, in the transaction that records it.
type GuestBookingNotice interface {
	GuestBookingTx(ctx context.Context, tx pgx.Tx, change GuestBookingChange) error
}

// GuestBookingChange is one guest change to a meeting, as its notice names it.
type GuestBookingChange struct {
	Meeting ids.UUID
	Change  string
	// Version is the invitation's version after the change, so a retried
	// request tells nobody twice and a second move tells them again.
	Version                    int64
	Host                       ids.UserID
	Team                       []ids.UUID
	Start, End                 time.Time
	PreviousStart, PreviousEnd time.Time
	Subject                    string
	// Guest is the booker as the roster resolved them: a contact or a lead.
	Guest connector.CalendarAttendee
}

// WithGuestBookingNotice binds the notice a guest's booking, move or cancel raises.
func (s *Store) WithGuestBookingNotice(notice GuestBookingNotice) *Store {
	clone := *s
	clone.guestBookings = notice
	return &clone
}

// WithGuestBookingNotice binds the notice a guest's booking, move or cancel raises.
func (h Handlers) WithGuestBookingNotice(notice GuestBookingNotice) Handlers {
	h.store = h.store.WithGuestBookingNotice(notice)
	return h
}

// tellOfGuestChange raises the notice when the guest, not the host, made the
// change. The public booking door is the only principal a guest acts as.
func (s *Store) tellOfGuestChange(ctx context.Context, tx pgx.Tx, row invitationRow, change string, previous connector.CalendarAppointment) error {
	if s.guestBookings == nil || invitationSource(ctx) != publicBookingSource {
		return nil
	}
	guest, known := bookerOf(row.Appointment)
	if !known {
		return nil
	}
	return s.guestBookings.GuestBookingTx(ctx, tx, GuestBookingChange{
		Meeting: row.ID, Change: change, Version: row.Version, Host: row.Host, Team: row.Team,
		Start: row.Appointment.Start, End: row.Appointment.End,
		PreviousStart: previous.Start, PreviousEnd: previous.End, Subject: row.Appointment.Subject, Guest: guest,
	})
}

// bookerOf is the guest who booked: the roster's first entry. An appointment
// stored before rosters has its one invitee and the record it landed on.
func bookerOf(appointment connector.CalendarAppointment) (connector.CalendarAttendee, bool) {
	if len(appointment.Roster) > 0 {
		return appointment.Roster[0], true
	}
	if len(appointment.Attendees) == 0 {
		return connector.CalendarAttendee{}, false
	}
	guest := connector.CalendarAttendee{Address: appointment.Attendees[0], Basis: connector.AttendeeHostNamed}
	switch {
	case !appointment.ContactID.IsZero():
		guest.Basis, guest.ID = connector.AttendeeContact, appointment.ContactID
	case !appointment.LeadID.IsZero():
		guest.Basis, guest.ID = connector.AttendeeLead, appointment.LeadID
	}
	return guest, true
}

// guestChangeOf names what an accepted invitation change did, or "" for one
// that tells the host nothing new.
func guestChangeOf(action crmcontracts.MeetingInvitationChangeAction) string {
	switch action {
	case crmcontracts.MeetingInvitationChangeActionReschedule:
		return GuestMoved
	case crmcontracts.MeetingInvitationChangeActionCancel:
		return GuestCanceled
	default:
		return ""
	}
}
