// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Closing a captured meeting the calendar says is off.
//
// A meeting reaches the timeline as `booked` and every surface that draws a day
// reads it that way — the schedule rail, the brief, the awaiting-outcome lane.
// When the organizer calls it off, or the seat whose calendar it is declines it,
// the provider simply stops listing the event: no later pull mentions it, so the
// row stands as booked forever and the rep keeps reading a meeting that is not
// happening.
//
// This is the write that closes it. It belongs here rather than in capture
// because this module owns `activity` and its status history; compose injects it
// into the capture Sink, which never imports a sibling.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// auditFieldMeetingStatus is the audit image's key for the column this writes.
const auditFieldMeetingStatus = "meeting_status"

// CancelCapturedMeetingTx marks the meeting captured under one connector's
// natural key as cancelled, and records the transition.
//
// It answers which activity it closed, and whether it closed one at all. Not
// finding a meeting is the ORDINARY case rather than a fault: most cancelled
// events were never worth capturing — an internal meeting, a solo block — so
// there is nothing under the key, and a calendar pull must not fail over it.
//
// Only an UNANSWERED meeting is closed — see cancellableFrom. A meeting somebody
// recorded as held or a no-show keeps that answer, and one already cancelled is
// left alone, so a resynced calendar writes no second audit row, no second event
// and no second transition. The status is compared under the row's own lock
// rather than before it, because a decision taken before the lock is a decision
// about a state that can move.
//
// `at` is the meeting's own scheduled start, and it is what the transition is
// stamped with. A pull that runs days after the fact would otherwise record the
// cancellation as having happened when we noticed, and every question about when
// bookings fell through would answer with the sync schedule.
//
// A caller that must prove its standing first calls CancelCapturedMeetingFor
// instead; this entry point carries no guard, for the caller named there.
func CancelCapturedMeetingTx(
	ctx context.Context, tx pgx.Tx, key connector.NaturalKey, at time.Time,
) (ids.ActivityID, bool, error) {
	return closeCapturedMeetingTx(ctx, tx, key, at, nil)
}

// CancelCapturedMeetingFor is CancelCapturedMeetingTx for a caller that must
// prove its standing first: a connector acting on a row it found by the
// provider's event id, which the provider check binds to the acting connector
// and not to the seat whose calendar is syncing.
func CancelCapturedMeetingFor(holds SeatStanding) func(
	ctx context.Context, tx pgx.Tx, key connector.NaturalKey, at time.Time,
) (ids.ActivityID, bool, error) {
	return func(
		ctx context.Context, tx pgx.Tx, key connector.NaturalKey, at time.Time,
	) (ids.ActivityID, bool, error) {
		return closeCapturedMeetingTx(ctx, tx, key, at, holds)
	}
}

func closeCapturedMeetingTx(
	ctx context.Context, tx pgx.Tx, key connector.NaturalKey, at time.Time, holds SeatStanding,
) (ids.ActivityID, bool, error) {
	if key.SourceSystem == "" || key.SourceID == "" {
		return ids.ActivityID{}, false, errors.New("activities: cancelling a captured meeting needs a natural key")
	}
	// The row FIRST, and locked, in the order every other writer of this table
	// takes it. The status is read under the same lock that will write it, so
	// two syncs landing at once cannot both decide the meeting still needs
	// closing and both record the transition.
	//
	// The kind is part of the WHERE rather than checked afterwards: a natural
	// key is unique across the table, so a non-meeting row under it is a
	// connector writing something other than a meeting, and cancelling it would
	// put a meeting status on a row whose kind forbids one (the activity CHECK
	// would refuse it, and the refusal would fail the whole pull).
	//
	// An ARCHIVED meeting is left alone, and that is a decision rather than an
	// oversight. Somebody retired that row deliberately; a calendar sync is not
	// the caller entitled to move its status back under them, and a cancellation
	// changes nothing a reader of an archived row can see.
	//
	// FOR UPDATE, not FOR NO KEY UPDATE: it waits out an import row in flight.
	// The standing check then sees the seat's own import once it commits.
	var id ids.ActivityID
	var status *string
	err := tx.QueryRow(ctx, `
		SELECT id, meeting_status FROM activity
		 WHERE source_system = $1 AND source_id = $2
		   AND kind = 'meeting' AND restricted_at IS NULL AND archived_at IS NULL
		 FOR UPDATE`,
		key.SourceSystem, key.SourceID).Scan(&id, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Never captured, not a meeting, archived, or under a statutory
			// hold. Nothing to close in any of the four.
			return ids.ActivityID{}, false, nil
		}
		return ids.ActivityID{}, false, fmt.Errorf("activities: reading the meeting being cancelled: %w", err)
	}
	if holds != nil {
		mine, err := holds(ctx, tx, id)
		if err != nil {
			return ids.ActivityID{}, false, err
		}
		if !mine {
			// Reported as not-found, and the ZERO id is the load-bearing half:
			// the caller reads a found row as "the natural key had the word"
			// and would otherwise send the cancellation on to whatever the
			// event's cross-door identity names.
			return ids.ActivityID{}, false, nil
		}
	}
	cancelled := string(commonapi.ActivityMeetingStatusCanceled)
	if !cancellableFrom(status) {
		return id, false, nil
	}
	if err := writeMeetingCancellationTx(ctx, tx, id, status, cancelled, at, key); err != nil {
		return ids.ActivityID{}, false, err
	}
	return id, true, nil
}

// cancellableFrom reports whether a meeting in this state is still a calendar
// sync's to close.
//
// Only an unanswered meeting is: NULL, which is what capture writes, and
// `booked`, which is what a human or the booking path writes. The other three
// are ANSWERS, and a sync must not overwrite one.
//
//   - `held` and `no_show` were recorded by somebody who knows what happened.
//     The calendar disagreeing later does not un-happen a meeting that took
//     place, and letting it win would delete the only record that it did —
//     silently, and on a schedule nobody is watching.
//   - `canceled` is already the answer this write would produce, so writing it
//     again would cost a second audit row and a second event saying nothing new.
//     This is what makes a resynced calendar free.
func cancellableFrom(status *string) bool {
	if status == nil {
		return true
	}
	return *status == string(commonapi.ActivityMeetingStatusBooked)
}

// writeMeetingCancellationTx performs the write shape: the column, its audit
// row, the event, and the transition the history is read from.
func writeMeetingCancellationTx(
	ctx context.Context, tx pgx.Tx, id ids.ActivityID,
	stored *string, cancelled string, at time.Time, key connector.NaturalKey,
) error {
	// The status pin re-states what the caller read under FOR UPDATE, so a
	// change that slipped in between writes nothing rather than overwriting it.
	// The archived and restricted predicates are re-stated here rather than
	// trusted to the caller's read: this is the statement that writes, and a
	// row that was retired between the lock and the write must not be moved by
	// it.
	var storedStart time.Time
	var startPrecision string
	err := tx.QueryRow(ctx, `
		UPDATE activity SET meeting_status = $2
		 WHERE id = $1 AND meeting_status IS NOT DISTINCT FROM $3
		   AND restricted_at IS NULL AND archived_at IS NULL
		 RETURNING occurred_at, occurred_precision`,
		id, cancelled, stored).Scan(&storedStart, &startPrecision)
	if errors.Is(err, pgx.ErrNoRows) {
		// The row moved under the lock. An audit row about a change that did not
		// happen would put a lie in the compliance trail.
		return nil
	}
	if err != nil {
		return fmt.Errorf("activities: cancelling the captured meeting %s: %w", id, err)
	}
	before := map[string]any{auditFieldMeetingStatus: optional.OrEmpty(stored)}
	after := map[string]any{auditFieldMeetingStatus: cancelled}
	auditID, err := storekit.Audit(ctx, tx, "update", "activity", id.UUID, before, after)
	if err != nil {
		return err
	}
	status := eventsapi.PublicEventActivityChangedFieldsMeetingStatus(cancelled)
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventActivityUpdated{
		ChangedFields: eventsapi.PublicEventActivityChangedFields{MeetingStatus: &status},
	}); err != nil {
		return err
	}
	// The history, through the ONE recorder every status writer reaches. The
	// scheduled start travels as the transition's own moment; the natural key
	// travels as its idempotency key, so a calendar resynced twice records one
	// cancellation.
	// The connector reports an instant. Only when it is the meeting's own
	// stored start does the meeting's precision apply to it.
	precision := PrecisionInstant
	if at.Equal(storedStart) {
		precision = startPrecision
	}
	scheduled := scheduledAs(at, precision)
	if at.IsZero() || !datasource.InstantInRange(at) {
		// An event whose start we could not read, or could not store. The
		// transition is still recorded, since the meeting was cancelled either
		// way. It carries no scheduled start: the zero instant would file it at
		// the beginning of history and count as a booking due in year one.
		scheduled = nil
	}
	return recordMeetingTransition(ctx, tx, meetingTransition{
		ActivityID:   id,
		Status:       cancelled,
		Scheduled:    scheduled,
		SourceSystem: &key.SourceSystem,
		SourceID:     &key.SourceID,
	})
}
