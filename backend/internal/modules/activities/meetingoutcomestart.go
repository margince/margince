// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// codeInFuture is the house code for a moment that has not come yet.
const codeInFuture = "in_future"

// MeetingNotTakenPlaceError refuses held or no_show on a meeting whose start
// has not passed.
type MeetingNotTakenPlaceError struct {
	// logging is set for a new meeting, whose start the caller may leave out.
	logging bool
}

func (e *MeetingNotTakenPlaceError) Error() string {
	message := "by its date or start time this meeting has not taken place yet, so it cannot be held or a no-show; use booked or canceled, or for a meeting with only a date, send the time it started"
	if e.logging {
		message += "; if it has just ended, log it with no start: leave out occurred_at, occurred_precision and meeting_intent"
	}
	return message
}

// FieldFault names meeting_status, the value the caller sent too early.
func (e *MeetingNotTakenPlaceError) FieldFault() (field, code, message string) {
	return auditFieldMeetingStatus, codeInFuture, e.Error()
}

// refuseOutcomeBeforeStart judges the status and start the patch leaves the
// meeting with, so a patch that moves a held meeting ahead is refused too.
func refuseOutcomeBeforeStart(ctx context.Context, tx pgx.Tx, current commonapi.Activity, in UpdateActivityInput) error {
	if current.Kind != commonapi.ActivityKindMeeting {
		return nil
	}
	status := in.MeetingStatus
	start, precision := current.OccurredAt, string(current.OccurredPrecision)
	if in.OccurredAt != nil {
		start = *in.OccurredAt
	}
	if in.OccurredPrecision != nil {
		precision = *in.OccurredPrecision
	}
	moved := !SameStoredStart(start, current.OccurredAt) || precision != string(current.OccurredPrecision)
	if status == nil && moved && current.MeetingStatus != nil && !in.clears(auditFieldMeetingStatus) {
		status = new(string(*current.MeetingStatus))
	}
	return refuseOutcomeAt(ctx, tx, status, &start, precision, in.recordedAt)
}

// refuseLoggedOutcomeBeforeStart is the same refusal for a meeting being
// logged. An undated one starts when it is recorded, so it has taken place.
func refuseLoggedOutcomeBeforeStart(ctx context.Context, tx pgx.Tx, in LogActivityInput) error {
	if in.Kind != KindMeeting {
		return nil
	}
	err := refuseOutcomeAt(ctx, tx, in.MeetingStatus, in.OccurredAt, storedPrecision(in.OccurredPrecision), in.recordedAt)
	if early, ok := errors.AsType[*MeetingNotTakenPlaceError](err); ok {
		early.logging = true
	}
	return err
}

// refuseOutcomeAt refuses held or no_show before the meeting took place at
// asOf. Took place is occurredday's SQL rule, the one awaitingOutcomeClause asks.
func refuseOutcomeAt(ctx context.Context, tx pgx.Tx, status *string, start *time.Time, precision string, asOf *time.Time) error {
	if !isMeetingOutcome(status) {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	at := sprintf("coalesce($%d::timestamptz, now())", arg(asOf))
	moment := sprintf(`SELECT coalesce($%d::timestamptz, %s) AS occurred_at, $%d::text AS occurred_precision`, arg(start), at, arg(precision))
	var took bool
	if err := tx.QueryRow(ctx, `SELECT `+occurredday.MeetingTookPlaceSQL("m", at)+` FROM (`+moment+`) m`, args...).Scan(&took); err != nil {
		return fmt.Errorf("activities: reading whether the meeting took place: %w", err)
	}
	if !took {
		return &MeetingNotTakenPlaceError{}
	}
	return nil
}

// statusAfterMove is the status a meeting keeps once its start moves. An
// outcome holds only where the new start has taken place; else it is booked.
func statusAfterMove(ctx context.Context, tx pgx.Tx, status *string, start time.Time, precision string, asOf *time.Time) (*string, error) {
	err := refuseOutcomeAt(ctx, tx, status, &start, precision, asOf)
	if _, early := errors.AsType[*MeetingNotTakenPlaceError](err); early {
		return new(string(commonapi.ActivityMeetingStatusBooked)), nil
	}
	return status, err
}

// SameStoredStart is whether start lands on stored once written: a Go time
// keeps nanoseconds; the column keeps microseconds.
func SameStoredStart(start, stored time.Time) bool {
	return start.Truncate(time.Microsecond).Equal(stored)
}

func isMeetingOutcome(status *string) bool {
	return status != nil && (*status == string(commonapi.ActivityMeetingStatusHeld) ||
		*status == string(commonapi.ActivityMeetingStatusNoShow) || *status == "rescheduled")
}

// ProbeLoggedOutcome asks, without writing, whether logging in would be
// refused for an outcome its meeting has not reached. An import's dry run asks.
func (s *Store) ProbeLoggedOutcome(ctx context.Context, in LogActivityInput) error {
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return err
	}
	if err := admitLoggedPrecision(&in); err != nil {
		return err
	}
	at := s.now()
	in.recordedAt = &at
	return s.tx(ctx, func(tx pgx.Tx) error { return refuseLoggedOutcomeBeforeStart(ctx, tx, in) })
}

// ProbeOutcome is ProbeLoggedOutcome for a patch of the activity id.
func (s *Store) ProbeOutcome(ctx context.Context, id ids.ActivityID, in UpdateActivityInput) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	at := s.now()
	in.recordedAt = &at
	return s.tx(ctx, func(tx pgx.Tx) error {
		current, err := readActivity(ctx, tx, id, storekit.LiveOnly)
		if err == nil {
			err = admitPatchPrecision(ctx, tx, current, &in)
		}
		if err != nil {
			return err
		}
		return refuseOutcomeBeforeStart(ctx, tx, current, in)
	})
}

// A replay that changes meeting status takes the ordinary audited update path.
func replayMovedTheMeeting(
	ctx context.Context, tx pgx.Tx, replay commonapi.Activity, in LogActivityInput,
) (commonapi.Activity, error) {
	if in.MeetingStatus == nil || *in.MeetingStatus == meetingStatusString(replay.MeetingStatus) {
		return replay, nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return commonapi.Activity{}, err
	}
	return updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](ids.UUID(replay.Id)), UpdateActivityInput{
		recordedAt:    in.recordedAt,
		MeetingStatus: in.MeetingStatus,
	})
}
