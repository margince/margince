// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// BookedCopyFolder retires a live calendar copy of a booked meeting onto the
// booking, and reports whether it did. Compose injects it, because the rule
// that a retirement loses nothing reads the capture tables.
type BookedCopyFolder func(ctx context.Context, tx pgx.Tx, duplicate, booking ids.ActivityID) (bool, error)

// WithBookedCopyFolder returns a copy that folds a colleague's calendar copy of
// a booking when delivery settles after the colleague's sync filed it.
func (s *Store) WithBookedCopyFolder(fold BookedCopyFolder) *Store {
	c := *s
	c.bookedCopyFolder = fold
	return &c
}

// deliveredMeetingKey is the meeting identity the delivered event gives the
// booking, or empty when delivery has not returned an iCalendar UID.
func deliveredMeetingKey(row invitationRow) string {
	if row.Receipt == nil || row.Receipt.UID == "" {
		return ""
	}
	return MeetingIdentityKey(row.Receipt.UID, row.Appointment.Start.Format(time.RFC3339Nano))
}

// BookedMeetingHoldsIdentityTx answers whether calendarCopy holds the meeting identity
// the booking's delivered event has now: its UID and current start.
func BookedMeetingHoldsIdentityTx(ctx context.Context, tx pgx.Tx, booking, calendarCopy ids.ActivityID) (bool, error) {
	row, err := readInvitation(ctx, tx, booking.UUID, false)
	if err != nil {
		return false, err
	}
	key := deliveredMeetingKey(row)
	if key == "" {
		return false, nil
	}
	holder, found, err := ResolveIdentity(ctx, tx, IdentityKindMeeting, key)
	return found && holder == calendarCopy, err
}

// foldCalendarCopyOfBooking settles a lost claim on the booking's meeting
// identity. A live meeting that no booking stands behind holds it when a
// colleague's calendar synced the event before delivery was settled. That copy
// folds onto the booking, which takes the identity from it.
func (s *Store) foldCalendarCopyOfBooking(ctx context.Context, tx pgx.Tx, booking ids.ActivityID, key string) error {
	if s.bookedCopyFolder == nil {
		return nil
	}
	holder, found, err := ResolveIdentity(ctx, tx, IdentityKindMeeting, key)
	if err != nil || !found || holder == booking {
		return err
	}
	_, err = s.bookedCopyFolder(ctx, tx, holder, booking)
	return err
}
