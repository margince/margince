// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/notices"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// guestBookingNotice tells each person a meeting holds time for that its guest
// booked, moved or canceled it, and stages the mail for those whose bookings
// class is on email. It runs in the guest's own transaction, so a refused
// booking tells nobody.
type guestBookingNotice struct{}

var guestBookingKinds = map[string]string{
	activities.GuestBooked:   notices.KindBookingMade,
	activities.GuestMoved:    notices.KindBookingMoved,
	activities.GuestCanceled: notices.KindBookingCanceled,
}

func (guestBookingNotice) GuestBookingTx(ctx context.Context, tx pgx.Tx, change activities.GuestBookingChange) error {
	kind, known := guestBookingKinds[change.Change]
	if !known {
		return fmt.Errorf("compose: a guest booking change %q has no notice", change.Change)
	}
	recipients := []ids.UserID{change.Host}
	for _, member := range change.Team {
		recipients = append(recipients, ids.From[ids.UserKind](member))
	}
	for _, recipient := range recipients {
		if err := tellOfGuestBooking(ctx, tx, kind, change, recipient); err != nil {
			return err
		}
	}
	return nil
}

func tellOfGuestBooking(ctx context.Context, tx pgx.Tx, kind string, change activities.GuestBookingChange, recipient ids.UserID) error {
	starts, err := readerClock(ctx, tx, change.Start, recipient)
	if err != nil {
		return err
	}
	line := guestBookingLine(kind, change, starts)
	line.Recipient = recipient
	noticeID, fresh, err := notices.NewStore(nil).CreateTxNew(ctx, tx, line)
	if err != nil || !fresh {
		return err
	}
	delivery, err := notices.DeliveryFor(ctx, tx, recipient, notices.ClassMeetingBooking)
	if err != nil || delivery != notices.DeliveryEmail {
		return err
	}
	queue, err := callerTxJobs()
	if err != nil {
		return err
	}
	return queue.EnqueueTx(ctx, tx, SendNotificationEmailArgs{NoticeID: noticeID.String()}, notificationMailOpts())
}

// guestBookingLine is the notice in words: who the guest is, which meeting, and
// when it starts on the reader's own clock.
func guestBookingLine(kind string, change activities.GuestBookingChange, starts string) notices.NewNotice {
	guest := strings.TrimSpace(change.Guest.Name)
	if guest == "" {
		guest = change.Guest.Address
	}
	code := "booking." + strings.TrimPrefix(kind, "booking_")
	subject := systemtext.Sentence(code+".subject", systemtext.Text(guest), systemtext.Text(change.Subject))
	body := systemtext.Sentence(code+".body", systemtext.Text(starts))
	return notices.NewNotice{
		Kind:       kind,
		Subject:    systemtext.Canonical(subject, textlang.English),
		Body:       systemtext.Canonical(body, textlang.English),
		SystemText: &systemtext.Message{Version: 1, Subject: subject, Body: body},
		DedupeKey:  kind + ":" + change.Meeting.String() + ":" + strconv.FormatInt(change.Version, 10),
		Target:     guestTarget(change.Guest),
	}
}

// guestTarget is the guest's record, which the notice opens. A colleague on
// the roster is never the booker, so only a contact or a lead is named.
func guestTarget(guest connector.CalendarAttendee) notices.Target {
	if guest.Basis != connector.AttendeeContact && guest.Basis != connector.AttendeeLead {
		return notices.Target{}
	}
	return notices.Target{Type: guest.Basis, ID: guest.ID}
}

// readerClock is the start as the reader's own wall clock reads it, in a form
// every language reads alike.
func readerClock(ctx context.Context, tx pgx.Tx, start time.Time, reader ids.UserID) (string, error) {
	var clock string
	err := tx.QueryRow(ctx, `SELECT to_char($1::timestamptz AT TIME ZONE `+occurredday.ZoneSQL(occurredday.Personal, "$2")+`, 'YYYY-MM-DD HH24:MI')`,
		start, reader).Scan(&clock)
	if err != nil {
		return "", fmt.Errorf("compose: reading the booking's start on the reader's clock: %w", err)
	}
	return clock, nil
}
