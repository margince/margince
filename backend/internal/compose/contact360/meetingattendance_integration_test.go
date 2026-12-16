// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// Who attends a meeting is the one rule Worklist and the morning mail use
// (storekit.MeetingResponsibilitySQL). The cards read it too, so a meeting that
// is a reader's on those surfaces is the reader's here, whichever writer made it.

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

const seatAddress = "a@authz.test"

// calendarMeeting lands a meeting through the calendar sink, as a sync of the
// owner's calendar does. The roster, when given, is settled the way a sync does.
func (f ownWork) calendarMeeting(t *testing.T, owner ids.UUID, at time.Time, parties ...connector.MessageParticipant) ids.UUID {
	t.Helper()
	event := ids.NewV7().String()
	ctx := f.e.ConnectorOwnerCtx(owner, "gcal")
	ref, err := f.e.CalendarSink().Upsert(ctx, connector.NormalizedRecord{
		EntityType: "activity",
		NaturalKey: connector.NaturalKey{SourceSystem: "gcal", SourceID: event},
		Fields:     capture.ActivityFields{Kind: "meeting", Subject: "Calendar review", OccurredAt: at},
		Links:      []datasource.EntityRef{{Type: "contact", ID: f.contact.UUID}},
		Source:     "gcal:" + event, CapturedBy: "connector:gcal",
		Raw: []byte(`{"id":"` + event + `"}`),
	})
	if err != nil {
		t.Fatalf("capturing the calendar meeting: %v", err)
	}
	if len(parties) == 0 {
		return ref.ID
	}
	err = database.WithTx(ctx, f.e.Pool, func(tx pgx.Tx) error {
		_, err := capture.SettleMeetingRosterTx(ctx, ctx, tx, ids.From[ids.ActivityKind](ref.ID),
			capture.MeetingRoster{Seat: owner, Parties: connector.Parties{Participants: parties}, Complete: true, Current: true}, nil)
		return err
	})
	if err != nil {
		t.Fatalf("settling the roster: %v", err)
	}
	return ref.ID
}

func (f ownWork) connectCalendar(t *testing.T, seat ids.UUID, address string) {
	t.Helper()
	f.e.WsExec(t, `INSERT INTO capture_connection (provider, user_id, status, account_label) VALUES ('gcal', $1, 'connected', $2)`, seat, address)
}

func TestAMeetingLoggedByHandBelongsToItsHostWithNoParticipantRow(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	// The card names the day. The meeting therefore stays on today's UTC date,
	// including when the suite runs in the last two hours of it.
	untilMidnight := f.now.Truncate(24 * time.Hour).Add(24 * time.Hour).Sub(f.now)
	meeting := f.log(t, f.e.Rep1, f.meetingInput("Contract review", f.now.Add(min(2*time.Hour, untilMidnight/2)), ""))

	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
	f.saysMeetingHeld(f.sam, t, "Priya Raman has a meeting here today")
}

func TestAnOrganizerOnACalendarMeetingAttendsIt(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.connectCalendar(t, f.e.Rep1, seatAddress)
	meeting := f.calendarMeeting(t, f.e.Rep1, f.now.Add(2*time.Hour),
		connector.MessageParticipant{Email: seatAddress, Role: connector.ParticipantRoleOrganizer})

	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
}

func TestTheOwnerOfACalendarWhoIsNotOnItsRosterDoesNotAttend(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.calendarMeeting(t, f.e.Rep1, f.now.Add(2*time.Hour))

	f.saysNoMeeting(f.priya, t, "Priya")
	f.saysNoMeeting(f.sam, t, "Sam")
}

func TestAnAppBookedMeetingBelongsToItsInvitationHost(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	meeting := f.calendarMeeting(t, f.e.Rep2, f.now.Add(2*time.Hour))
	f.e.WsExec(t, `INSERT INTO meeting_invitation (activity_id, host_user_id, provider, calendar_id, appointment, status, management_hash, management_ref)
		VALUES ($1, $2, 'gcal', 'primary', '{}', 'confirmed', $3, 'ref')`, meeting, f.e.Rep1, ids.NewV7().String())

	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
}

func TestADeclinedSeatDoesNotAttend(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.connectCalendar(t, f.e.Rep1, seatAddress)
	f.calendarMeeting(t, f.e.Rep1, f.now.Add(2*time.Hour), connector.MessageParticipant{
		Email: seatAddress, Role: connector.ParticipantRoleAttendee, Response: connector.ResponseDeclined,
	})

	f.saysNoMeeting(f.priya, t, "Priya")
}

func TestAMeetingExactlyAtTheHorizonLeads(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	meeting := f.log(t, f.e.Rep1, f.meetingInput("At the edge", f.now.Add(72*time.Hour), ""))

	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
}

func TestAMeetingJustBeyondTheHorizonDoesNotLead(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.log(t, f.e.Rep1, f.meetingInput("Past the edge", f.now.Add(72*time.Hour+time.Second), ""))

	f.saysNoMeeting(f.priya, t, "Priya")
}
