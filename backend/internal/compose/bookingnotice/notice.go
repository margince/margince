// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package bookingnotice tells a meeting's host what its guest did on a booking
// page: booked, moved or canceled it. Each colleague on a team link hears too.
package bookingnotice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// Notice writes the notices in the guest's own transaction, so a refused
// booking tells nobody. StageMail queues the mail for one written notice; it
// runs only for a reader whose bookings class is on email.
type Notice struct {
	StageMail func(ctx context.Context, tx pgx.Tx, notice ids.UUID) error
}

var kindOf = map[string]string{
	activities.GuestBooked:   notices.KindBookingMade,
	activities.GuestMoved:    notices.KindBookingMoved,
	activities.GuestCanceled: notices.KindBookingCanceled,
}

// Mailed says the notice kind is one this package writes, and so one the mail
// worker sends on its own.
func Mailed(kind string) bool {
	for _, mine := range kindOf {
		if mine == kind {
			return true
		}
	}
	return false
}

// GuestBookingTx tells the host and each team colleague, one notice each.
func (n Notice) GuestBookingTx(ctx context.Context, tx pgx.Tx, change activities.GuestBookingChange) error {
	kind, known := kindOf[change.Change]
	if !known {
		return fmt.Errorf("bookingnotice: a guest change %q has no notice", change.Change)
	}
	recipients := []ids.UUID{change.Host.UUID}
	for _, member := range change.Team {
		if !slices.Contains(recipients, member) {
			recipients = append(recipients, member)
		}
	}
	readers, err := guestReaders(ctx, tx, change.Guest, recipients)
	if err != nil {
		return err
	}
	for _, recipient := range recipients {
		named, live := readers[recipient]
		if !live {
			continue
		}
		if err := n.tell(ctx, tx, kind, change, ids.From[ids.UserKind](recipient), named); err != nil {
			return err
		}
	}
	return nil
}

// guestReaders answers, for each live recipient, whether they may open the
// guest's record. One who may not still hears of the meeting, without the guest.
func guestReaders(ctx context.Context, tx pgx.Tx, guest connector.CalendarAttendee, recipients []ids.UUID) (map[ids.UUID]bool, error) {
	members, err := identity.MemberPrincipalsTx(ctx, tx, identity.RbacObjects{}, recipients)
	if err != nil {
		return nil, err
	}
	readers := make(map[ids.UUID]bool, len(members))
	about := target(guest)
	var asked []ids.UUID
	var principals []principal.Principal
	for _, recipient := range recipients {
		if member, live := members[recipient]; live {
			readers[recipient] = false
			asked, principals = append(asked, recipient), append(principals, member)
		}
	}
	if about.Type == "" || len(principals) == 0 {
		return readers, nil
	}
	refusals, err := auth.AdmitReaders(ctx, tx, about.Type, about.ID, principals)
	if err != nil {
		return nil, err
	}
	for i, refusal := range refusals {
		if readers[asked[i]], err = auth.Admitted(refusal); err != nil {
			return nil, err
		}
	}
	return readers, nil
}

func (n Notice) tell(ctx context.Context, tx pgx.Tx, kind string, change activities.GuestBookingChange, recipient ids.UserID, named bool) error {
	zone, err := dayrule.Zone(ctx, tx, occurredday.Personal, recipient.UUID)
	if err != nil {
		return err
	}
	if !named {
		change.Guest, change.Subject = connector.CalendarAttendee{}, ""
	}
	line := Line(kind, change, change.Start.In(zone))
	line.Recipient = recipient
	written, fresh, err := notices.NewStore(nil).CreateTxNew(ctx, tx, line)
	if err != nil || !fresh || !named {
		return err
	}
	delivery, err := notices.DeliveryFor(ctx, tx, recipient, notices.ClassMeetingBooking)
	if err != nil || delivery != notices.DeliveryEmail {
		return err
	}
	return n.StageMail(ctx, tx, written)
}

// Line shows both slots of a move on the reader's clock.
func Line(kind string, change activities.GuestBookingChange, starts time.Time) notices.NewNotice {
	code := "booking." + strings.TrimPrefix(kind, "booking_")
	subject := guestSubject(code, change)
	slot := systemtext.Text(bookingTime(starts, change.End))
	body := systemtext.Sentence(code+".body", slot)
	if kind == notices.KindBookingMoved && !change.PreviousStart.IsZero() {
		previous := bookingTime(change.PreviousStart.In(starts.Location()), change.PreviousEnd)
		body = systemtext.Sentence("booking.moved.times", systemtext.Text(previous), slot)
	}
	return notices.NewNotice{
		Kind:       kind,
		Subject:    systemtext.Canonical(subject, textlang.English),
		Body:       systemtext.Canonical(body, textlang.English),
		SystemText: &systemtext.Message{Version: 1, Subject: subject, Body: body},
		DedupeKey:  notices.BookingKey(kind, change.Meeting, change.Version),
		Target:     target(change.Guest),
	}
}

// Include both dates on overnight meetings and both offsets when the clocks change.
func bookingTime(start, end time.Time) string {
	const stamp = "2006-01-02 15:04"
	const zone = "-07:00"
	if !end.After(start) {
		return start.Format(stamp + " " + zone)
	}
	end = end.In(start.Location())
	_, first := start.Zone()
	_, last := end.Zone()
	if first != last || start.YearDay() != end.YearDay() || start.Year() != end.Year() {
		return start.Format(stamp+" "+zone) + " – " + end.Format(stamp+" "+zone)
	}
	return start.Format(stamp) + "–" + end.Format("15:04 "+zone)
}

// guestSubject names the guest and the meeting. A guest the reader may not open
// was cleared, and so was the meeting's title, which often names the guest too.
func guestSubject(code string, change activities.GuestBookingChange) *systemtext.Component {
	guest := strings.TrimSpace(change.Guest.Name)
	if guest == "" {
		guest = change.Guest.Address
	}
	if guest == "" {
		return systemtext.Sentence(code + ".subject_unnamed")
	}
	return systemtext.Sentence(code+".subject", systemtext.Text(guest), systemtext.Text(change.Subject))
}

// target keeps the guest's record for access checks. The booker is always
// a contact or a lead; anything else names no record.
func target(guest connector.CalendarAttendee) notices.Target {
	switch guest.Basis {
	case connector.AttendeeContact:
		return notices.Target{Type: "contact", ID: guest.ID}
	case connector.AttendeeLead:
		return notices.Target{Type: "lead", ID: guest.ID}
	default:
		return notices.Target{}
	}
}

// GuestReadable says the reader may still open the guest a notice names, so
// its mail may name them. A guest erased or hidden since is not mailed about.
func GuestReadable(ctx context.Context, db *database.DB, about notices.Target) (bool, error) {
	store := contacts.NewStore(db)
	var err error
	switch about.Type {
	case "contact":
		_, err = store.GetContact(ctx, ids.From[ids.ContactKind](about.ID), storekit.LiveOnly)
	case "lead":
		_, err = store.GetLead(ctx, ids.From[ids.LeadKind](about.ID), storekit.LiveOnly)
	default:
		return false, nil
	}
	if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) {
		return false, nil
	}
	return err == nil, err
}
