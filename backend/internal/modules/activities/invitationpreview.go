// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// A meeting with a generated video call carries no location, so the guest
// gets one meeting link and not the stored address beside it.
func invitationAppointment(profile activitiesapi.SchedulingProfile, in activitiesapi.MeetingInvitationRequest) connector.CalendarAppointment {
	videoCall := videoCallFor(profile, in.VideoCall)
	location := in.Location
	if videoCall {
		location = ""
	}
	appointment := connector.CalendarAppointment{
		ContactID: ids.UUID(in.ContactId), CalendarID: profile.CalendarId, Subject: in.Subject, Description: in.Description,
		Location: location, Start: in.Start, End: in.End, Attendees: []string{string(in.AttendeeEmail)},
		VideoCall: videoCall, EmailReminder: profile.EmailReminder != nil && *profile.EmailReminder,
	}
	setBookedStartIntent(&appointment, in.StartIntent)
	return appointment
}

// PreviewInvitation reads the proposed delivery without reserving time or contacting a provider.
func (s *Store) PreviewInvitation(ctx context.Context, host ids.UserID, in activitiesapi.MeetingInvitationRequest) (connector.CalendarAppointment, error) {
	actor, err := schedulingHost(ctx)
	if err != nil {
		return connector.CalendarAppointment{}, err
	}
	if actor != host {
		if err := auth.RequireAdmin(ctx); err != nil {
			return connector.CalendarAppointment{}, err
		}
	}
	if err := validateInvitation(in); err != nil {
		return connector.CalendarAppointment{}, err
	}
	if err := admitBookedStart(in.StartIntent, &in.Start, &in.End); err != nil {
		return connector.CalendarAppointment{}, err
	}
	if !in.End.After(in.Start) {
		return connector.CalendarAppointment{}, errBookingEndNotAfterStart
	}
	profile, err := s.hostSchedulingProfile(ctx, host)
	if err != nil {
		return connector.CalendarAppointment{}, err
	}
	if profile.Provider == "" || profile.CalendarId == "" {
		return connector.CalendarAppointment{}, apperrors.ErrInvalidArgument
	}
	appointment := invitationAppointment(profile, in)
	if s.calendar == nil {
		return appointment, nil
	}
	roster, err := s.resolveRoster(ctx, host, in, invitationIntent{})
	if err != nil {
		return connector.CalendarAppointment{}, err
	}
	appointment.Attendees, appointment.Roster = rosterAddresses(roster), roster
	return appointment, nil
}
