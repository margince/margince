// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/meetingoutcome"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const fieldFollowUpTask = "follow_up_task"

type followUpFieldError struct{ Field, Message string }

func (e *followUpFieldError) Error() string { return e.Message }

// FieldFault reports the refused source or assignee through either write surface.
func (e *followUpFieldError) FieldFault() (string, string, string) {
	return e.Field, faultInvalid, e.Message
}

func followUpFieldsFrom(req activitiesapi.CreateActivityRequest, in *LogActivityInput) error {
	if req.SourceActivityId != nil {
		in.SourceActivityID = new(ids.UUID(*req.SourceActivityId))
	}
	if err := recordedMeetingFrom(req, in); err != nil {
		return err
	}
	if req.FollowUpTask == nil {
		return nil
	}
	followUp, err := followUpTaskInput(*req.FollowUpTask, req.Source)
	if err != nil {
		return err
	}
	in.FollowUpTask = &followUp
	return nil
}

func followUpTaskInput(task activitiesapi.ActivityFollowUpTask, source string) (LogActivityInput, error) {
	return TaskInputFrom(commonapi.CreateTaskRequest{
		Subject: task.Subject, Body: task.Body, DueAt: task.DueAt, DueHasTime: task.DueHasTime, DueIntent: task.DueIntent,
		AssigneeId: task.AssigneeId, Source: source,
	})
}

func validateFollowUpShape(in LogActivityInput) error {
	if in.FollowUpTask != nil {
		if in.Kind != string(commonapi.ActivityKindMeeting) && in.Kind != string(commonapi.ActivityKindCall) && in.Kind != string(commonapi.ActivityKindNote) {
			return &followUpFieldError{Field: fieldFollowUpTask, Message: "Only a meeting, call or note can create a follow-up task."}
		}
		if in.FollowUpTask.Kind != string(commonapi.ActivityKindTask) {
			return &followUpFieldError{Field: fieldFollowUpTask, Message: "A follow-up must be a task."}
		}
	}
	if in.SourceActivityID == nil {
		return nil
	}
	if (in.Kind != string(commonapi.ActivityKindTask) && in.Kind != string(commonapi.ActivityKindNote) && in.Kind != string(commonapi.ActivityKindCall) && in.Kind != string(commonapi.ActivityKindMeeting)) || in.RequestActivityID != nil {
		return &followUpFieldError{Field: filterSourceActivityID, Message: "Only a task or a logged outcome can name its source. Accept an email request through request_activity_id instead."}
	}
	return nil
}

func prepareFollowUpSource(ctx context.Context, tx pgx.Tx, in *LogActivityInput) error {
	if err := validateFollowUpShape(*in); err != nil {
		return err
	}
	if in.SourceActivityID == nil {
		return nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	source, err := readActivityContent(ctx, tx, ids.From[ids.ActivityKind](*in.SourceActivityID), storekit.LiveOnly)
	if err != nil {
		return err
	}
	if source.Kind == commonapi.ActivityKindTask && in.Kind == string(commonapi.ActivityKindTask) {
		return &followUpFieldError{Field: filterSourceActivityID, Message: "Choose a conversation or note as the source, rather than another task."}
	}
	if in.Kind != string(commonapi.ActivityKindTask) {
		if source.Kind != commonapi.ActivityKindTask {
			return &followUpFieldError{Field: filterSourceActivityID, Message: "Choose the task this outcome answers."}
		}
		if len(in.Links) == 0 && source.Links != nil {
			for _, link := range *source.Links {
				in.Links = append(in.Links, ActivityLinkInput{EntityType: string(link.EntityType), EntityID: ids.UUID(link.EntityId)})
			}
		}
		return nil
	}
	assignee := taskAssignee(ctx, *in)
	if assignee != nil {
		seat, err := sourceHolder(ctx, tx, assignee.UUID, in.sourceAuthority)
		if err != nil {
			return err
		}
		err = auth.EnsureActivityContentVisibleLive(principal.WithActor(ctx, seat), tx, *in.SourceActivityID)
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
			return &followUpFieldError{Field: fieldAssignee, Message: "Choose a colleague who can read the source conversation."}
		}
		if err != nil {
			return err
		}
	}
	if len(in.Links) == 0 {
		actor, ok := principal.Actor(ctx)
		if !ok {
			return apperrors.ErrPermissionDenied
		}
		filing, err := readRequestFiling(ctx, tx, *in.SourceActivityID, actor)
		if err != nil {
			return err
		}
		for _, link := range filing.links {
			in.Links = append(in.Links, link.ActivityLinkInput)
		}
	}
	return nil
}

// prepareLoggedActivity settles the input before anything reads it: the text a
// row of its kind stores, its follow-up source and its duration.
func prepareLoggedActivity(ctx context.Context, tx pgx.Tx, in *LogActivityInput) error {
	if err := in.admitPickedTimes(); err != nil {
		return err
	}
	maskTextOfKind(commonapi.ActivityKind(in.Kind), &in.Subject, &in.Body)
	if err := admitLoggedPrecision(in); err != nil {
		return err
	}
	if err := checkLoggedSender(*in); err != nil {
		return err
	}
	if err := prepareFollowUpSource(ctx, tx, in); err != nil {
		if !optionalReviewEvidence(*in, err) {
			return err
		}
		in.SourceActivityID = nil
	}
	if err := admitTaskTime(in); err != nil {
		return err
	}
	if !in.confirmedDue {
		if err := checkDueWindow(in.DueAt, orWallClock(in.recordedAt)); err != nil {
			return err
		}
	}
	if err := validateActivityDuration(in.DurationSeconds); err != nil {
		return err
	}
	keys := []string{in.ThreadKey}
	if in.SourceSystem != nil && *in.SourceSystem == connector.EmailSourceSystem && in.SourceID != nil {
		keys = append(keys, *in.SourceID)
	}
	return storekit.LockThreadKeysTx(ctx, tx, keys...)
}

func preparePatchedTaskSource(ctx context.Context, tx pgx.Tx, current commonapi.Activity, in UpdateActivityInput) error {
	if in.sourceActivityID == nil || in.recordsMeeting {
		return nil
	}
	return prepareFollowUpSource(ctx, tx, &LogActivityInput{sourceAuthority: in.sourceAuthority, Kind: string(current.Kind), SourceActivityID: in.sourceActivityID, AssigneeID: in.AssigneeID})
}

func admitOutcomeFollowUp(ctx context.Context, current commonapi.Activity, in UpdateActivityInput) error {
	if current.Kind != commonapi.ActivityKindMeeting || in.MeetingStatus == nil || *in.MeetingStatus != meetingoutcome.Held {
		return &followUpFieldError{Field: fieldFollowUpTask, Message: "Add a next step while marking a meeting held."}
	}
	if current.MeetingStatus != nil && string(*current.MeetingStatus) == meetingoutcome.Held {
		return &followUpFieldError{Field: fieldFollowUpTask, Message: "This meeting is already held. Add another task from the meeting instead."}
	}
	return auth.Require(ctx, "activity", principal.ActionCreate)
}

func (s *Store) writeOutcomeFollowUp(ctx context.Context, tx pgx.Tx, meeting commonapi.Activity, task activitiesapi.ActivityFollowUpTask) error {
	followUp, err := followUpTaskInput(task, "manual")
	if err != nil {
		return err
	}
	followUp.SourceActivityID = new(ids.UUID(meeting.Id))
	_, _, err = s.logActivityAndReadTranscript(ctx, tx, followUp)
	return err
}

// The review still belongs to its holder if access changes before approval.
// Its deal link and dedupe key stand independently of the evidence.
func optionalReviewEvidence(in LogActivityInput, err error) bool {
	if in.SourceSystem == nil || *in.SourceSystem != provenance.OvernightReconcileSource ||
		in.Source != provenance.OvernightReconcileSource || in.Kind != string(commonapi.ActivityKindTask) || in.SourceActivityID == nil ||
		len(in.Links) != 1 || in.Links[0].EntityType != linkEntityDeal {
		return false
	}
	var field *followUpFieldError
	return errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) ||
		errors.Is(err, apperrors.ErrPermissionDenied) || errors.As(err, &field) && field.Field == fieldAssignee
}
