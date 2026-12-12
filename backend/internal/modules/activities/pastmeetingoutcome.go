// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const auditFieldMeetingCanceledBy = "meeting_canceled_by"

func checkCanceledBy(in UpdateActivityInput) error {
	if in.MeetingCanceledBy == nil {
		return nil
	}
	if in.MeetingStatus == nil || *in.MeetingStatus != string(crmcontracts.ActivityMeetingStatusCanceled) {
		return &SchedulingArgumentError{Field: auditFieldMeetingCanceledBy, Code: "only_when_canceled", Message: "Choose who called it off together with Cancelled."}
	}
	switch *in.MeetingCanceledBy {
	case "them", "us", "other":
		return nil
	}
	return &SchedulingArgumentError{Field: auditFieldMeetingCanceledBy, Code: "invalid_choice", Message: "Choose Them, Us or Other."}
}

func admitInvitationOutcomePatch(ctx context.Context, tx pgx.Tx, current crmcontracts.Activity, in UpdateActivityInput) error {
	onlyOutcome := in.OccurredAt == nil && in.OccurredPrecision == nil && in.DurationSeconds == nil && in.Subject == nil && in.Body == nil && !in.clears(auditFieldMeetingStatus)
	if onlyOutcome && in.MeetingStatus != nil && (*in.MeetingStatus == string(crmcontracts.ActivityMeetingStatusCanceled) || *in.MeetingStatus == "rescheduled") {
		err := refuseOutcomeAt(ctx, tx, new("held"), &current.OccurredAt, string(current.OccurredPrecision), in.recordedAt)
		if err == nil {
			if *in.MeetingStatus == string(crmcontracts.ActivityMeetingStatusCanceled) {
				return releasePastInvitationTx(ctx, tx, ids.UUID(current.Id))
			}
			return nil
		}
		if _, future := errors.AsType[*MeetingNotTakenPlaceError](err); !future {
			return err
		}
	}
	return refuseActiveInvitationPatch(ctx, tx, ids.UUID(current.Id))
}

// A past cancellation records history without asking the calendar to send anything.
func releasePastInvitationTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	row, err := readInvitation(ctx, tx, id, true)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if !invitationHoldsMeeting(row.Status) {
		return nil
	}
	before := row
	row.Status, row.Command, row.Version = invitationCanceled, "none", row.Version+1
	_, err = tx.Exec(ctx, `UPDATE meeting_invitation SET status = @status, command = @command,
        version = @version, updated_at = now() WHERE activity_id = @id`,
		pgx.NamedArgs{"id": id, "status": row.Status, "command": row.Command, fieldVersion: row.Version})
	if err != nil {
		return err
	}
	return auditInvitation(ctx, tx, &before, row)
}
