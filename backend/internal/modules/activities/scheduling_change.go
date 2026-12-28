// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// ChangeInvitation requires host authority and a current invitation version.
func (s *Store) ChangeInvitation(ctx context.Context, id ids.UUID, in commonapi.MeetingInvitationChange) (commonapi.MeetingInvitation, error) {
	host, err := schedulingHost(ctx)
	if err != nil {
		return commonapi.MeetingInvitation{}, err
	}
	return s.applyInvitationChange(ctx, host, id, in)
}

func (s *Store) applyInvitationChange(ctx context.Context, host ids.UserID, id ids.UUID, in commonapi.MeetingInvitationChange) (commonapi.MeetingInvitation, error) {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return commonapi.MeetingInvitation{}, err
	}
	buffer, err := s.rescheduleBuffer(ctx, host, id, in)
	if err != nil {
		return commonapi.MeetingInvitation{}, err
	}

	var result invitationRow
	err = s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockInvitationHolders(ctx, tx, host, id); err != nil {
			return err
		}
		if _, err := readActivity(ctx, tx, ids.From[ids.ActivityKind](id), storekit.LiveOnly); err != nil {
			return err
		}
		row, err := readInvitation(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if row.Host != host {
			return apperrors.ErrPermissionDenied
		}
		if row.Version != in.Version {
			return apperrors.ErrConflict
		}
		before := row
		if err := transitionInvitation(ctx, tx, &row, in, buffer); err != nil {
			return err
		}
		actor, _ := principal.Actor(ctx)
		row.Appointment.PassportID = actor.PassportID
		row.Version++
		args := schedulingArgs{}
		// Keep an in-flight save fenced until its receipt or lease expires.
		query := `UPDATE meeting_invitation SET appointment=` + args.add(row.Appointment) + `,status=` + args.add(row.Status) + `,command=` + args.add(row.Command) + `,version=` + args.add(row.Version) + `,next_attempt_at=` + args.add(s.now()) + `,attempts=0,updated_at=now() WHERE activity_id=` + args.add(id)
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			return err
		}
		if err := auditInvitation(ctx, tx, &before, row); err != nil {
			return err
		}
		if change := guestChangeOf(in.Action); change != "" {
			if err := s.tellOfGuestChange(ctx, tx, row, change, before.Appointment); err != nil {
				return err
			}
		}
		// Read back as stored: the status trigger clears the reason a row
		// that stops waiting no longer has.
		result, err = readInvitation(ctx, tx, id, false)
		return err
	})
	return invitationView(result), err
}

// rescheduleBuffer checks a reschedule's new times before any lock is taken,
// and answers the buffer the move keeps. Other changes keep no buffer.
func (s *Store) rescheduleBuffer(ctx context.Context, host ids.UserID, id ids.UUID, in commonapi.MeetingInvitationChange) (int, error) {
	if in.Action != commonapi.MeetingInvitationChangeActionReschedule {
		return 0, nil
	}
	if in.Start == nil || in.End == nil {
		return 0, errBookingEndNotAfterStart
	}
	if err := admitBookedStart(in.StartIntent, in.Start, in.End); err != nil {
		return 0, err
	}
	return s.validateInvitationMove(ctx, host, id, *in.Start, *in.End)
}

// DeliverInvitations uses a fenced lease. A timeout retains the reservation and stable
// provider request id; it never turns an uncertain send into a fresh event.
func (s *Store) DeliverInvitations(ctx context.Context) error {
	if s.calendar == nil {
		return apperrors.ErrPermissionDenied
	}
	faults := []error{s.resumeParkedInvitations(ctx)}
	for range 10 {
		row, found, err := s.claimInvitation(ctx)
		if err != nil {
			return err
		}
		if !found {
			break
		}
		deliveryCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		receipt, err := s.executeInvitation(deliveryCtx, row)
		cancel()
		if finishErr := s.finishInvitation(ctx, row, receipt, err); finishErr != nil {
			faults = append(faults, finishErr, s.finishInvitation(ctx, row, receipt, finishErr))
		}
	}
	return errors.Join(faults...)
}

func (s *Store) claimInvitation(ctx context.Context) (invitationRow, bool, error) {
	var row invitationRow
	found := false
	err := s.tx(ctx, func(tx pgx.Tx) error {
		args := schedulingArgs{}
		now := args.add(s.now())
		rows, err := tx.Query(ctx, `SELECT activity_id FROM meeting_invitation WHERE (status IN ('pending','rescheduling','canceling') OR (status='erased' AND NOT cleanup_complete)) AND next_attempt_at<=`+now+` AND (lease_until IS NULL OR lease_until<`+now+`) ORDER BY next_attempt_at LIMIT 1 FOR UPDATE SKIP LOCKED`, args...)
		if err != nil {
			return err
		}
		var id ids.UUID
		if rows.Next() {
			err = rows.Scan(&id)
			found = true
		}
		rows.Close()
		if err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if !found {
			return nil
		}
		row, err = readInvitation(ctx, tx, id, false)
		if err != nil {
			return err
		}
		before := row
		row.Attempts++
		row.Version++
		row.ClaimedAt = s.now()
		args = schedulingArgs{}
		query := `UPDATE meeting_invitation SET attempts=` + args.add(row.Attempts) + `,version=` + args.add(row.Version) + `,lease_until=` + args.add(s.now().Add(3*time.Minute)) + ` WHERE activity_id=` + args.add(id)
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			return err
		}
		return auditInvitation(ctx, tx, &before, row)
	})
	return row, found, err
}

func (s *Store) finishInvitation(ctx context.Context, claimed invitationRow, receipt *connector.CalendarReceipt, deliveryErr error) error {
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := lockSlotHolders(ctx, tx, claimed.Host, claimed.Team); err != nil {
			return err
		}
		row, err := readInvitation(ctx, tx, claimed.ID, true)
		if err != nil {
			return err
		}
		if row.Status == invitationErased {
			return s.finishErasedInvitation(ctx, tx, row, claimed, receipt, deliveryErr)
		}
		if row.Version != claimed.Version {
			return s.finishSupersededInvitation(ctx, tx, row, claimed, receipt)
		}
		before := row
		parked := false
		if deliveryErr != nil && calendarAuthFailure(deliveryErr) {
			if parked, err = s.parkInvitationAndQueue(ctx, tx, &row, claimed.ClaimedAt); err != nil {
				return err
			}
		}
		switch {
		case parked:
			// The whole queue waits for the host; no back-off applies.
		case deliveryErr != nil && row.Attempts >= 5:
			markAttention(&row, attentionDeliveryFailed, row.ID)
		case deliveryErr != nil:
			// An ordinary failure is retried after its back-off.
		default:
			row.Receipt = receipt
			row.Status = invitationConfirmed
			if row.Command == invitationCancel {
				row.Status = invitationCanceled
			}
			if err := s.settleInvitation(ctx, tx, row, row.Command == invitationUpdate); err != nil {
				return err
			}
		}
		row.Version++
		args := schedulingArgs{}
		query := `UPDATE meeting_invitation SET status=` + args.add(row.Status) + `,receipt=` + args.add(row.Receipt) + `,attention_reason=` + args.add(row.AttentionReason) + `,attention_episode=` + args.add(row.AttentionEpisode) + `,version=` + args.add(row.Version) + `,next_attempt_at=` + args.add(s.now().Add(time.Duration(row.Attempts)*time.Minute)) + `,lease_until=NULL,updated_at=now() WHERE activity_id=` + args.add(row.ID)
		if _, err := tx.Exec(ctx, query, args...); err != nil {
			return err
		}
		if err := auditInvitation(ctx, tx, &before, row); err != nil {
			return err
		}
		if before.Status == invitationNeedsAttention || row.Status != invitationNeedsAttention {
			return nil
		}
		return s.tellHost(ctx, tx, row)
	})
}

// rescheduled is true only when this settlement delivers a Margince reschedule.
func (s *Store) settleInvitation(ctx context.Context, tx pgx.Tx, row invitationRow, rescheduled bool) error {
	current, err := readActivity(ctx, tx, ids.From[ids.ActivityKind](row.ID), storekit.LiveOnly)
	if err != nil {
		return err
	}
	at := s.now()
	status := new(string(commonapi.ActivityMeetingStatusBooked))
	stored := meetingStatusString(current.MeetingStatus)
	// A reschedule that moves the start leaves its outcome with the old slot.
	if isMeetingOutcome(&stored) && (!rescheduled || SameStoredStart(row.Appointment.Start, current.OccurredAt)) {
		status = &stored
	}
	status, err = statusAfterMove(ctx, tx, status, row.Appointment.Start, PrecisionInstant, &at)
	if err != nil {
		return err
	}
	if row.Status == invitationCanceled {
		status = new(invitationCanceled)
	}
	id := ids.From[ids.ActivityKind](row.ID)
	// Provider receipts identify the organizer's intent without taking the natural
	// key of a colleague's independently captured attendee copy.
	seconds := int(row.Appointment.End.Sub(row.Appointment.Start) / time.Second)
	if _, err := updateActivityInTx(ctx, tx, id, UpdateActivityInput{calendarSettlement: true, recordedAt: &at, OccurredAt: &row.Appointment.Start, MeetingIntent: bookedStartIntent(row.Appointment), MeetingStatus: status, DurationSeconds: &seconds}); err != nil {
		return err
	}

	if key := deliveredMeetingKey(row); key != "" {
		held, err := ClaimIdentity(ctx, tx, id, IdentityKindMeeting, key, "calendar_booking")
		if err != nil || held {
			return err
		}
		return s.foldCalendarCopyOfBooking(ctx, tx, id, key)
	}
	return nil
}

func refuseActiveInvitationPatch(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	held, err := invitationHeldMeetings(ctx, tx, []ids.UUID{id})
	if err != nil {
		return err
	}
	if held[id] {
		return &SchedulingArgumentError{Field: KindMeeting, Code: "calendar_managed", Message: "Change or cancel this meeting through its calendar invitation"}
	}
	return nil
}

// invitationHeldMeetings answers which of the activities a live invitation
// holds. The archive refusal and the archivable flag both ask it, so the flag
// never offers an archive the write refuses.
func invitationHeldMeetings(ctx context.Context, tx pgx.Tx, activityIDs []ids.UUID) (map[ids.UUID]bool, error) {
	out := make(map[ids.UUID]bool, len(activityIDs))
	if len(activityIDs) == 0 {
		return out, nil
	}
	args := schedulingArgs{}
	rows, err := tx.Query(ctx, `SELECT m.activity_id FROM meeting_invitation m WHERE m.activity_id = ANY(`+args.add(activityIDs)+`) AND `+InvitationHoldsMeetingSQL("m"), args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading which meetings a live invitation holds: %w", err)
	}
	held, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading which meetings a live invitation holds: %w", err)
	}
	for _, id := range held {
		out[id] = true
	}
	return out, nil
}

// calendarManaged reports whether a live invitation holds the meeting, so its
// slot and wording change only through the calendar.
func calendarManaged(meeting commonapi.Activity) bool {
	return meeting.InvitationStatus != nil && invitationHoldsMeeting(string(*meeting.InvitationStatus))
}

// releasedInvitationStatuses no longer hold their meeting. An erased invitation
// was withdrawn with its guest.
var releasedInvitationStatuses = []string{invitationCanceled, invitationErased}

// InvitationHoldsMeetingSQL is invitationHoldsMeeting over the status column of
// the meeting_invitation row aliased alias, a compile-time identifier.
func InvitationHoldsMeetingSQL(alias string) string {
	return pgx.Identifier{alias}.Sanitize() + ".status NOT IN ('" + strings.Join(releasedInvitationStatuses, "', '") + "')"
}

func invitationHoldsMeeting(status string) bool {
	return !slices.Contains(releasedInvitationStatuses, status)
}

func transitionInvitation(ctx context.Context, tx pgx.Tx, row *invitationRow, in commonapi.MeetingInvitationChange, buffer int) error {
	switch in.Action {
	case commonapi.MeetingInvitationChangeActionReschedule:
		if row.Status != invitationConfirmed {
			return apperrors.ErrConflict
		}
		if err := reserveSlotHolders(ctx, tx, row.Host, row.Team, *in.Start, *in.End, buffer, row.ID); err != nil {
			return err
		}
		row.Appointment.Start, row.Appointment.End = *in.Start, *in.End
		setBookedStartIntent(&row.Appointment, in.StartIntent)
		row.Status, row.Command = invitationRescheduling, invitationUpdate
	case invitationCancel:
		if row.Status == invitationCanceled || row.Status == invitationCanceling || row.Status == invitationErased {
			return apperrors.ErrConflict
		}
		row.Status, row.Command = invitationCanceling, invitationCancel
	case "retry":
		if row.Status != invitationNeedsAttention {
			return apperrors.ErrConflict
		}
		row.Status = pendingFor(row.Command)
	default:
		return apperrors.ErrConflict
	}
	return nil
}

//nolint:nilnil // Authoritative provider absence completes a cancellation without a receipt.
func (s *Store) executeInvitation(ctx context.Context, row invitationRow) (*connector.CalendarReceipt, error) {
	if err := s.calendar.Check(ctx, row.Host, row.Provider); err != nil {
		return row.Receipt, err
	}
	if row.Command != invitationCancel {
		appointment := row.Appointment
		if appointment.VideoCall {
			appointment.Location = ""
		}
		if row.Receipt != nil {
			appointment.EventID = row.Receipt.EventID
		}
		return s.deliverInvitation(ctx, row, appointment)
	}
	receipt := row.Receipt
	if receipt == nil {
		appointment := row.Appointment
		appointment.Cancel = true
		found, err := s.calendar.Lookup(ctx, row.Host, row.Provider, appointment)
		if err != nil {
			return nil, err
		}
		receipt = found
	}
	if receipt == nil {
		return nil, nil
	}
	return receipt, s.calendar.Cancel(ctx, row.Host, row.Provider, row.Calendar, receipt.EventID)
}

func changesInvitation(in UpdateActivityInput) bool {
	return in.OccurredAt != nil || in.OccurredPrecision != nil || in.DurationSeconds != nil || in.Subject != nil || in.Body != nil ||
		(in.MeetingStatus != nil && !isMeetingOutcome(in.MeetingStatus)) || in.clears(auditFieldMeetingStatus)
}
