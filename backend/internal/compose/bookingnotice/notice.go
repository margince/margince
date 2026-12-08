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
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/dayrule"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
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
	recipients := []ids.UserID{change.Host}
	for _, member := range change.Team {
		if member != change.Host.UUID && !slices.Contains(recipients, ids.From[ids.UserKind](member)) {
			recipients = append(recipients, ids.From[ids.UserKind](member))
		}
	}
	for _, recipient := range recipients {
		if err := n.tell(ctx, tx, kind, change, recipient); err != nil {
			return err
		}
	}
	return nil
}

func (n Notice) tell(ctx context.Context, tx pgx.Tx, kind string, change activities.GuestBookingChange, recipient ids.UserID) error {
	zone, err := dayrule.Zone(ctx, tx, occurredday.Personal, recipient.UUID)
	if err != nil {
		return err
	}
	line := Line(kind, change, change.Start.In(zone))
	line.Recipient = recipient
	written, fresh, err := notices.NewStore(nil).CreateTxNew(ctx, tx, line)
	if err != nil || !fresh {
		return err
	}
	delivery, err := notices.DeliveryFor(ctx, tx, recipient, notices.ClassMeetingBooking)
	if err != nil || delivery != notices.DeliveryEmail {
		return err
	}
	return n.StageMail(ctx, tx, written)
}

// Line is the notice in words: who the guest is, which meeting, and when it
// starts. The start is on the reader's own clock, written alike in every language.
func Line(kind string, change activities.GuestBookingChange, starts time.Time) notices.NewNotice {
	guest := strings.TrimSpace(change.Guest.Name)
	if guest == "" {
		guest = change.Guest.Address
	}
	code := "booking." + strings.TrimPrefix(kind, "booking_")
	subject := systemtext.Sentence(code+".subject", systemtext.Text(guest), systemtext.Text(change.Subject))
	body := systemtext.Sentence(code+".body", systemtext.Text(starts.Format("2006-01-02 15:04")))
	return notices.NewNotice{
		Kind:       kind,
		Subject:    systemtext.Canonical(subject, textlang.English),
		Body:       systemtext.Canonical(body, textlang.English),
		SystemText: &systemtext.Message{Version: 1, Subject: subject, Body: body},
		DedupeKey:  kind + ":" + change.Meeting.String() + ":" + strconv.FormatInt(change.Version, 10),
		Target:     target(change.Guest),
	}
}

// target is the guest's record, which the notice opens. The booker is always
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
