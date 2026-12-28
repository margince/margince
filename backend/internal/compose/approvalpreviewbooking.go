// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"time"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (r approvalPreviewReader) bookingPreview(ctx context.Context, approval commonapi.Approval, out *commonapi.ApprovalPreview) (*commonapi.ApprovalPreview, error) {
	out.Version, out.State = 2, previewIncompleteState
	in, err := commercialRequest[activitiesapi.BookMeetingJSONRequestBody](approval)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	host, err := bookingPreviewHost(approval, in)
	if previewUnavailable(err) {
		return out, nil
	}
	command := bookingPreviewCommand(in, host)
	if in.Subject == nil || *in.Subject == "" {
		command.Subject = r.activities.DefaultMeetingSubject(ctx)
	}
	if err := r.requireBookingPreviewTarget(ctx, approval, command); err != nil {
		if previewUnavailable(err) {
			return out, nil
		}
		return nil, err
	}
	hostValue, err := r.referenceValue(ctx, bulkParamOwner, host.String())
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	linked, err := r.bookingPreviewLinks(ctx, command.Links)
	if previewUnavailable(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	details := bookingDetails(in, command, hostValue, linked)
	out.Details, out.Effects = &details, &[]string{"record_meeting_only"}
	if err := r.appendBookingConsent(ctx, in, out); err != nil {
		if previewUnavailable(err) {
			return out, nil
		}
		return nil, err
	}
	out.State = previewReadyState
	return out, r.currentEvidence(ctx, approval, out)
}

func bookingPreviewHost(approval commonapi.Approval, in activitiesapi.BookMeetingJSONRequestBody) (ids.UUID, error) {
	if in.HostUserId != nil {
		return ids.UUID(*in.HostUserId), nil
	}
	actor, err := creationActor(approval)
	if err == nil && !actor.UserID.IsZero() {
		return actor.UserID, nil
	}

	return ids.Nil, apperrors.ErrInvalidArgument
}

func bookingPreviewCommand(in activitiesapi.BookMeetingJSONRequestBody, host ids.UUID) agents.BookMeetingCommand {
	out := agents.BookMeetingCommand{HostUserID: &host, Start: in.Start, End: in.End, Subject: activities.DefaultMeetingSubject}
	if in.Subject != nil && *in.Subject != "" {
		out.Subject = *in.Subject
	}
	for _, link := range in.Links {
		out.Links = append(out.Links, agents.RecordLink{EntityType: string(link.EntityType), EntityID: ids.UUID(link.EntityId)})
	}
	return out
}

func (r approvalPreviewReader) bookingPreviewLinks(ctx context.Context, requested []agents.RecordLink) ([]commonapi.ApprovalPreviewDetail, error) {
	unique, err := agents.UniqueRecordLinks(requested)
	if err != nil {
		return nil, err
	}
	links := make([]activities.ActivityLinkInput, 0, len(unique))
	for _, link := range unique {
		item := activities.ActivityLinkInput{EntityType: link.EntityType, EntityID: link.EntityID}
		if err := activities.CheckActivityLinkKind(activities.KindMeeting, item); err != nil {
			return nil, err
		}
		links = append(links, item)
	}
	return r.previewLinkedRecords(ctx, links)
}

func bookingDetails(in activitiesapi.BookMeetingJSONRequestBody, command agents.BookMeetingCommand, hostValue commonapi.ApprovalPreviewValue, linked []commonapi.ApprovalPreviewDetail) []commonapi.ApprovalPreviewDetail {
	details := []commonapi.ApprovalPreviewDetail{
		previewDetail(activityTargetSubject, command.Subject),
		previewDetail("meeting_start", in.Start.Format(time.RFC3339Nano)),
		previewDetail("meeting_end", in.End.Format(time.RFC3339Nano)),
		{Field: "meeting_host", Value: hostValue},
	}
	details = append(details, linked...)
	if in.AttendeeEmails != nil {
		for _, address := range *in.AttendeeEmails {
			details = append(details, previewDetail("intended_attendee", string(address)))
		}
	}
	return details
}

func (r approvalPreviewReader) requireBookingPreviewTarget(ctx context.Context, approval commonapi.Approval, command agents.BookMeetingCommand) error {
	call := agents.NewBookMeetingCall(r.records, nil, command)
	if err := call.Guards(ctx); err != nil {
		var invalid *agents.BadArgsError
		if previewUnavailable(err) || errors.As(err, &invalid) {
			return apperrors.ErrInvalidArgument
		}
		return err
	}
	subject, err := call.Subject(ctx)
	if err != nil {
		return err
	}
	if approval.TargetEntityId == nil || approval.TargetEntityType == nil || subject.TargetID != ids.UUID(*approval.TargetEntityId) || subject.TargetType != *approval.TargetEntityType {
		return apperrors.ErrInvalidArgument
	}
	return nil
}
