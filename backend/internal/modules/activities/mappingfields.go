// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// normalizeTranscriptBody holds a transcript to a call or meeting and stores
// its body in the one normalized form.
func normalizeTranscriptBody(in *LogActivityInput) error {
	if in.SourceSystem == nil || *in.SourceSystem != transcriptSourceSystem {
		return nil
	}
	if in.Kind != string(commonapi.ActivityKindCall) && in.Kind != string(commonapi.ActivityKindMeeting) {
		return &TranscriptKindError{Kind: in.Kind}
	}
	var body string
	if in.Body != nil {
		body = *in.Body
	}
	normalized, err := normalizeTranscript(body)
	if err != nil {
		return err
	}
	in.Body = &normalized
	return nil
}

// requireTaskSubject holds the task create's rule on this door too: a task is
// its subject.
func requireTaskSubject(in *LogActivityInput) error {
	if in.Kind != string(activitiesapi.CreateActivityRequestKindCreateActivityRequestKindTask) {
		return nil
	}
	var raw string
	if in.Subject != nil {
		raw = *in.Subject
	}
	subject, err := taskSubject(raw)
	if err != nil {
		return err
	}
	in.Subject = &subject
	return nil
}

// addressingFrom carries where the entry went and what it is about. The caller
// states the transport; the kind does not name one.
func addressingFrom(req activitiesapi.CreateActivityRequest, in *LogActivityInput) {
	if req.ChannelProvider != nil {
		in.ChannelProvider = *req.ChannelProvider
	}
	if req.Direction != nil {
		d := string(*req.Direction)
		in.Direction = &d
	}
	if req.SenderContactId != nil {
		sender := ids.UUID(*req.SenderContactId)
		in.SenderContactID = &sender
	}
	if req.Links != nil {
		for _, link := range *req.Links {
			in.Links = append(in.Links, ActivityLinkInput{
				EntityType: string(link.EntityType),
				EntityID:   ids.UUID(link.EntityId),
			})
		}
	}
}

// meetingPeopleFrom carries the host and attendees, refusing either on a kind
// that has no such people rather than dropping it.
func meetingPeopleFrom(req activitiesapi.CreateActivityRequest, in *LogActivityInput) error {
	if req.HostUserId != nil {
		if in.Kind != string(commonapi.ActivityKindMeeting) {
			return &KindFieldError{Field: "host_user_id", Only: "a meeting"}
		}
		in.HostUserID = idArg[ids.UserKind](req.HostUserId)
	}
	if req.AttendeeUserIds != nil {
		if in.Kind != KindMeeting && in.Kind != string(commonapi.ActivityKindCall) {
			return &KindFieldError{Field: fieldAttendeeUserIDs, Only: onlyMeetingOrCall}
		}
		for _, attendee := range *req.AttendeeUserIds {
			in.AttendeeUserIDs = append(in.AttendeeUserIDs, ids.From[ids.UserKind](ids.UUID(attendee)))
		}
	}
	return nil
}
