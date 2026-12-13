// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

const (
	auditInvitationStatus = "invitation_status"
	auditInvitationRoster = "attendees"
)

const (
	invitationPending        = "pending"
	invitationConfirmed      = "confirmed"
	invitationNeedsAttention = "needs_attention"
	invitationCanceled       = "canceled"
	invitationCancel         = "cancel"
	invitationUpdate         = "update"
	invitationCanceling      = "canceling"
	invitationRescheduling   = "rescheduling"
	invitationErased         = "erased"
	fieldDurationSeconds     = "duration_seconds"
)

// InvitationAwaitsCalendar reports a status the delivery pass still owes the
// calendar. The claim query and the meeting_invitation_due index spell the same
// list as SQL literals, because a partial index matches only a literal predicate.
func InvitationAwaitsCalendar(status string) bool {
	switch status {
	case invitationPending, invitationRescheduling, invitationCanceling:
		return true
	}
	return false
}

type invitationRow struct {
	ID             ids.UUID
	Host           ids.UserID
	Provider       string
	Calendar       string
	Appointment    connector.CalendarAppointment
	Receipt        *connector.CalendarReceipt
	ReminderStatus string
	Status         string
	Version        int64
	Command        string
	Attempts       int
	ManagementRef  string
	PublicIntent   *publicBookingIntent
	// AttentionReason and AttentionEpisode say why a needs_attention row
	// waits, and which disconnect parked it; both are NULL otherwise.
	AttentionReason  *string
	AttentionEpisode *ids.UUID
	// ClaimedAt is when this delivery attempt began, in memory only.
	ClaimedAt time.Time
	// Team is the colleagues of a team booking link whose time this meeting
	// holds beside its host. Empty on every other booking.
	Team []ids.UUID
	// Page is the booking page a public booking came through, nil otherwise.
	Page *ids.UUID
}

type schedulingArgs []any

//craft:ignore naked-any SQL values cross this boundary with their driver types intact
func (a *schedulingArgs) add(value any) string {
	*a = append(*a, value)
	return fmt.Sprintf("$%d", len(*a))
}

func invitationView(row invitationRow) crmcontracts.MeetingInvitation {
	out := crmcontracts.MeetingInvitation{
		Id: crmcontracts.Id(row.ID), Status: crmcontracts.MeetingInvitationStatus(row.Status),
		Start: row.Appointment.Start, End: row.Appointment.End, Subject: row.Appointment.Subject, Location: row.Appointment.Location, Version: row.Version,
		StartIntent: bookedStartIntent(row.Appointment),
	}
	reminder := crmcontracts.MeetingInvitationReminderStatus(row.ReminderStatus)
	out.ReminderStatus = &reminder
	out.VideoCall = &row.Appointment.VideoCall
	if row.Provider != "" {
		provider := crmcontracts.MeetingInvitationProvider(row.Provider)
		out.Provider = &provider
	}
	if row.Receipt != nil && row.Receipt.URL != "" {
		out.CalendarUrl = &row.Receipt.URL
	}
	if row.Receipt != nil && row.Receipt.VideoURL != "" {
		out.VideoUrl = &row.Receipt.VideoURL
	}
	if row.AttentionReason != nil {
		reason := crmcontracts.MeetingInvitationAttentionReason(*row.AttentionReason)
		out.AttentionReason = &reason
	}
	return out
}

// guestInvitationView is what a management or proposal link may show: the
// host's calendar link and provider describe the host's account, not the meeting.
func guestInvitationView(out crmcontracts.MeetingInvitation) crmcontracts.MeetingInvitation {
	out.CalendarUrl, out.Provider, out.AttentionReason = nil, nil, nil
	return out
}

// validateInvitee is validateInvitation for a reservation, whose invitee is
// the request's contact or the lead a public booking landed on.
func validateInvitee(in crmcontracts.MeetingInvitationRequest, intent invitationIntent) error {
	if intent.Lead.IsZero() {
		return validateInvitation(in)
	}
	in.ContactId = crmcontracts.Id(intent.Lead.UUID)
	return validateInvitation(in)
}

// invitee is the record the meeting is filed on.
func invitee(in crmcontracts.MeetingInvitationRequest, intent invitationIntent) ActivityLinkInput {
	if !intent.Lead.IsZero() {
		return ActivityLinkInput{EntityType: linkEntityLead, EntityID: intent.Lead.UUID}
	}
	return ActivityLinkInput{EntityType: linkEntityContact, EntityID: ids.UUID(in.ContactId)}
}

func validateInvitation(in crmcontracts.MeetingInvitationRequest) error {
	if err := httperr.RequireBodyID("contact_id", ids.UUID(in.ContactId)); err != nil {
		return err
	}
	address, err := mail.ParseAddress(string(in.AttendeeEmail))
	if err != nil || address.Address != string(in.AttendeeEmail) || utf8.RuneCountInString(in.Subject) > 200 || !values.HasVisibleText(in.Subject) || utf8.RuneCountInString(in.Description) > 5000 || utf8.RuneCountInString(in.Location) > 1000 {
		return &SchedulingArgumentError{Field: "invitation", Code: faultInvalid, Message: "Enter a valid attendee email and meeting details"}
	}
	return nil
}

// CreateInvitation reserves time before queuing an idempotent provider invitation.
func (s *Store) CreateInvitation(ctx context.Context, in crmcontracts.MeetingInvitationRequest) (crmcontracts.MeetingInvitation, error) {
	host, err := schedulingHost(ctx)
	if err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	return s.reserveAndQueueInvitation(ctx, host, in, invitationIntent{})
}

func (s *Store) reserveAndQueueInvitation(ctx context.Context, host ids.UserID, in crmcontracts.MeetingInvitationRequest, intent invitationIntent) (crmcontracts.MeetingInvitation, error) {
	if err := validateInvitee(in, intent); err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	if err := admitBookedStart(in.StartIntent, &in.Start, &in.End); err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	profile, err := s.validateInvitationTime(ctx, host, in.Start, in.End)
	if err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	if err := s.validateTeamTime(ctx, intent.Team, profile, in.Start, in.End, ids.Nil, nil); err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	// A lead booker was found by this very address on this request, and the
	// provider save checks the lead again (compose schedulingCalendar.Save).
	if intent.Lead.IsZero() {
		if err := s.calendar.CheckRecipient(ctx, host, ids.UUID(in.ContactId), string(in.AttendeeEmail)); err != nil {
			return crmcontracts.MeetingInvitation{}, err
		}
	}
	roster, err := s.resolveRoster(ctx, host, withTeamAttendees(in, intent.Team), intent)
	if err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	token, hash, err := storekit.MintToken()
	if err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	ref, err := s.sealMeetingLink(ctx, token)
	if err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	row := invitationRow{PublicIntent: intent.Public, ManagementRef: ref, Host: host, Provider: string(profile.Provider), Calendar: profile.CalendarId, ReminderStatus: "off", Status: invitationPending, Version: 1, Command: "create"}
	row.Appointment = invitationAppointment(profile, in)
	row.Appointment.LeadID = intent.Lead.UUID
	row.Team = teamIDs(intent.Team)
	if intent.Page != ids.Nil {
		row.Page = &intent.Page
	}
	row.Appointment.Attendees, row.Appointment.Roster = rosterAddresses(roster), roster
	if intent.DescriptionFromBooker {
		row.Appointment.Description = ""
	}
	if row.Appointment.EmailReminder {
		row.ReminderStatus = invitationPending
	}
	actor, _ := principal.Actor(ctx)
	row.Appointment.PassportID = actor.PassportID
	err = s.insertInvitation(ctx, &row, in, intent, profile.BufferMinutes, hash)
	if err != nil {
		s.discardMeetingLink(ctx, err, ref)
	}
	if _, conflict := storekit.ExclusionViolation(err); conflict {
		err = &SlotTakenError{Start: in.Start}
	}
	if err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	out := invitationView(row)
	out.ManagementToken = &token
	return out, nil
}

func reserveInvitation(ctx context.Context, tx pgx.Tx, host ids.UserID, start, end time.Time, buffer int, exclude ids.UUID) error {
	padding := time.Duration(buffer) * time.Minute
	busy, err := localMeetingSlots(ctx, tx, host, start.Add(-padding), end.Add(padding), exclude)
	if err != nil {
		return err
	}
	if overlapsAny(slot{Start: start.Add(-padding), End: end.Add(padding)}, busy) {
		return &SlotTakenError{Start: start}
	}
	return nil
}

func readInvitation(ctx context.Context, tx pgx.Tx, id ids.UUID, lock bool) (invitationRow, error) {
	args := schedulingArgs{}
	query := `SELECT activity_id,host_user_id,provider,calendar_id,appointment,receipt,status,version,command,attempts,management_ref,reminder_status,public_intent,attention_reason,attention_episode,team_user_ids,booking_page_id FROM meeting_invitation WHERE activity_id=` + args.add(id)
	if lock {
		query += " FOR UPDATE"
	}
	var row invitationRow
	err := tx.QueryRow(ctx, query, args...).Scan(&row.ID, &row.Host, &row.Provider, &row.Calendar, &row.Appointment, &row.Receipt, &row.Status, &row.Version, &row.Command, &row.Attempts, &row.ManagementRef, &row.ReminderStatus, &row.PublicIntent, &row.AttentionReason, &row.AttentionEpisode, &row.Team, &row.Page)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, apperrors.ErrNotFound
	}
	if err != nil {
		return row, err
	}
	// Every read, delivery and settlement sees the chosen clock under current
	// zone rules, as the meeting's own read does (occurredday.BookedStartSQL).
	return row, admitBookedStart(bookedStartIntent(row.Appointment), &row.Appointment.Start, &row.Appointment.End)
}

func auditInvitation(ctx context.Context, tx pgx.Tx, before *invitationRow, after invitationRow) error {
	var audit ids.UUID
	var err error
	if before == nil {
		audit, err = storekit.AuditEvent(ctx, tx, "create", "activity", after.ID, map[string]any{auditInvitationStatus: after.Status, auditReminderStatus: after.ReminderStatus, auditInvitationRoster: rosterAudit(after.Appointment.Roster)})
	} else {
		audit, err = storekit.Audit(ctx, tx, "update", "activity", after.ID, map[string]any{auditInvitationStatus: before.Status, auditReminderStatus: before.ReminderStatus}, map[string]any{auditInvitationStatus: after.Status, auditReminderStatus: after.ReminderStatus})
	}
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, audit, after.ID, crmcontracts.InternalEventMeetingInvitationUpdated{Status: after.Status, Version: after.Version})
}

// Invitation hands back the meeting's subject, location and calendar link,
// so it asks the CONTENT gate rather than the discover gate.
func (s *Store) Invitation(ctx context.Context, id ids.UUID) (crmcontracts.MeetingInvitation, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return crmcontracts.MeetingInvitation{}, err
	}
	var row invitationRow
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if _, err := readActivityContent(ctx, tx, ids.From[ids.ActivityKind](id), storekit.LiveOnly); err != nil {
			return err
		}
		var err error
		row, err = readInvitation(ctx, tx, id, false)
		return err
	})
	return invitationView(row), err
}

func invitationSource(ctx context.Context) string {
	actor, _ := principal.Actor(ctx)
	if actor.ID == publicBookingActor {
		return publicBookingSource
	}
	return sourceManual
}

func (s *Store) insertInvitation(ctx context.Context, row *invitationRow, in crmcontracts.MeetingInvitationRequest, intent invitationIntent, buffer int, hash string) error {
	host, proposalID := row.Host, intent.ProposalID
	return s.tx(ctx, func(tx pgx.Tx) error {
		if proposalID != ids.Nil {
			if err := s.lockOpenProposal(ctx, tx, proposalID); err != nil {
				return err
			}
		}
		// The page lock comes before every host lock, on every path that takes both.
		if intent.DescriptionFromBooker || len(row.Team) > 0 {
			if err := confirmTeamTx(ctx, tx, host, intent.Page, row.Team); err != nil {
				return err
			}
		}
		if err := lockSlotHolders(ctx, tx, host, row.Team); err != nil {
			return err
		}
		if err := admitPublicBookingIntent(ctx, tx, row.PublicIntent); err != nil {
			return err
		}
		if err := reserveSlotHolders(ctx, tx, host, row.Team, in.Start, in.End, buffer, ids.Nil); err != nil {
			return err
		}
		seconds := int(in.End.Sub(in.Start) / time.Second)
		activity, _, err := s.LogActivityTx(ctx, tx, LogActivityInput{
			SystemText: &systemtext.Message{Subject: systemtext.Prose(systemtext.Quote, ""), Body: systemtext.Prose(systemtext.Quote, "")},
			Kind:       KindMeeting, Subject: &in.Subject, Body: &in.Description,
			OccurredAt: &in.Start, MeetingIntent: in.StartIntent, DurationSeconds: &seconds, HostUserID: &host, ClaimsHostSlot: true,
			Links: invitationLinks(in, intent), LinksFromRequest: in.Links != nil, Source: invitationSource(ctx),
		})
		if err != nil {
			return err
		}
		row.ID = ids.UUID(activity.Id)
		if err := stampInvitationAttendees(ctx, tx, ids.From[ids.ActivityKind](row.ID), host, row.Appointment.Roster); err != nil {
			return err
		}
		if invitationSource(ctx) == publicBookingSource {
			for _, holder := range slotHolders(host, row.Team) {
				if _, err := s.CloseTasksAnsweredByBookingTx(ctx, tx, ids.From[ids.ActivityKind](row.ID), holder, invitationLinks(in, intent)); err != nil {
					return err
				}
				if _, err := s.SettleRequestsByBookingTx(ctx, tx, ids.From[ids.ActivityKind](row.ID), holder, invitationLinks(in, intent), string(in.AttendeeEmail)); err != nil {
					return err
				}
			}
		}
		if !intent.Lead.IsZero() {
			if s.leadQualifyTasks != nil {
				if err := s.leadQualifyTasks.FileLeadBookingTx(ctx, tx, intent.Lead, row.ID); err != nil {
					return err
				}
			}
		}
		row.Appointment.RequestID = row.ID.String()
		args := schedulingArgs{}
		values := []string{args.add(row.ID), args.add(host), args.add(row.Provider), args.add(row.Calendar), args.add(row.Appointment), args.add(row.Status), args.add(hash), args.add(row.ManagementRef), args.add(s.now()), args.add(row.ReminderStatus), args.add(row.PublicIntent), args.add(s.now()), args.add(row.Team), args.add(row.Page)}
		_, err = tx.Exec(ctx, `INSERT INTO meeting_invitation(activity_id,host_user_id,provider,calendar_id,appointment,status,management_hash,management_ref,next_attempt_at,reminder_status,public_intent,created_at,team_user_ids,booking_page_id) VALUES (`+strings.Join(values, ",")+`)`, args...)
		if err != nil {
			return err
		}
		// The door's own flag: Public is nil for a booking sent without a key.
		if intent.DescriptionFromBooker {
			if _, err := stampBookingPageUseTx(ctx, tx, host, intent.Page, s.now()); err != nil {
				return err
			}
		}
		if proposalID != ids.Nil {
			if err := consumeProposal(ctx, tx, proposalID, row.ID); err != nil {
				return err
			}
		}
		if err := auditInvitation(ctx, tx, nil, *row); err != nil {
			return err
		}
		if err := s.tellOfGuestChange(ctx, tx, *row, GuestBooked); err != nil {
			return err
		}
		return s.keepFirstMeetingPrepTx(ctx, tx, *row, GuestBooked)
	})
}
