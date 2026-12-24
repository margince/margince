// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package contact360_test

// A meeting the reader attends within three days leads the top card of the
// company and the contact. A meeting only colleagues attend gives one quiet
// line that names who has it, and never tells the reader to prepare.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// meetingAt logs a booked meeting with the contact, which reaches the company
// through their employer, then seats
// each attendee on it with an attendee row.
func (f ownWork) meetingAt(t *testing.T, subject string, at time.Time, attendees ...ids.UUID) ids.UUID {
	t.Helper()
	return f.loggedMeeting(t, subject, at, "", attendees)
}

// dayMeeting is a meeting with a date and no time.
func (f ownWork) dayMeeting(t *testing.T, subject string, at time.Time, attendees ...ids.UUID) ids.UUID {
	t.Helper()
	return f.loggedMeeting(t, subject, occurredday.Anchor(at), activities.PrecisionDay, attendees)
}

func (f ownWork) loggedMeeting(t *testing.T, subject string, at time.Time, precision string, attendees []ids.UUID) ids.UUID {
	t.Helper()
	in := f.meetingInput(subject, at, precision)
	for _, seat := range attendees {
		in.AttendeeUserIDs = append(in.AttendeeUserIDs, ids.From[ids.UserKind](seat))
	}
	return f.log(t, attendees[0], in)
}

func (f ownWork) meetingInput(subject string, at time.Time, precision string) activities.LogActivityInput {
	status := "booked"
	return activities.LogActivityInput{
		Kind: "meeting", Subject: &subject, MeetingStatus: &status, OccurredAt: &at, OccurredPrecision: precision,
		Source: "manual",
		Links:  []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.contact.UUID}},
	}
}

// log writes the meeting as the seat, so the seat is its host.
func (f ownWork) log(t *testing.T, seat ids.UUID, in activities.LogActivityInput) ids.UUID {
	t.Helper()
	ctx := f.e.As(seat, []ids.UUID{f.e.Team1}, testworkspace.AdminPerms)
	logged, _, err := f.e.Activities.LogActivity(ctx, in)
	if err != nil {
		t.Fatalf("logging the meeting: %v", err)
	}
	return ids.UUID(logged.Id)
}

// leadsWithMeeting fails unless the reader's card on both pages is the prep
// card for the meeting, and its action opens that meeting's brief.
func (f ownWork) leadsWithMeeting(reader context.Context, t *testing.T, who string, meeting ids.UUID) {
	t.Helper()
	for page, card := range f.cards(reader, t) {
		to := card.RecommendedAction.Destination
		if card.Rule != commonapi.ContactMomentRuleMeetingPrep || !cardCites(card, meeting) {
			t.Errorf("%s's %s card = %q (%s), want the prep card for meeting %s", who, page, card.Headline, card.Rule, meeting)
		}
		if card.RecommendedAction.Kind != commonapi.ContactMomentActionKindOpenMeetingBrief ||
			to == nil || to.Surface != commonapi.ContactMomentDestinationSurfaceMeetingBrief ||
			to.EntityId == nil || ids.UUID(*to.EntityId) != meeting {
			t.Errorf("%s's %s card action = %+v, want the brief of meeting %s", who, page, card.RecommendedAction, meeting)
		}
	}
}

// saysMeetingHeld fails unless both pages show the quiet card with the line,
// whose action opens that page's meetings.
func (f ownWork) saysMeetingHeld(reader context.Context, t *testing.T, line string) {
	t.Helper()
	opens := map[string]ids.UUID{"company": f.company.UUID, "contact": f.contact.UUID}
	for page, card := range f.cards(reader, t) {
		to := card.RecommendedAction.Destination
		if card.Rule != commonapi.ContactMomentRuleNothingNeeded || card.Headline != line {
			t.Errorf("the %s card = %q (%s), want the quiet card saying %q", page, card.Headline, card.Rule, line)
		}
		if to == nil || to.Surface != commonapi.ContactMomentDestinationSurfaceMeetingList ||
			to.EntityId == nil || ids.UUID(*to.EntityId) != opens[page] {
			t.Errorf("the %s card action = %+v, want the meetings of %s", page, card.RecommendedAction, opens[page])
		}
	}
}

// saysNoMeeting fails unless neither page's card mentions a meeting.
func (f ownWork) saysNoMeeting(reader context.Context, t *testing.T, who string) {
	t.Helper()
	for page, card := range f.cards(reader, t) {
		if card.Rule == commonapi.ContactMomentRuleMeetingPrep || strings.Contains(card.Headline, "meeting") {
			t.Errorf("%s's %s card speaks about a meeting: %q (%s)", who, page, card.Headline, card.Rule)
		}
	}
}

func TestAMeetingTheReaderAttendsLeadsBothCardsAheadOfAnOverdueTask(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.task(t, "Send the revised quote", f.e.Rep1, 3)
	meeting := f.meetingAt(t, "Contract review", f.now.Add(2*time.Hour), f.e.Rep1)

	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
}

func TestAnAgentActingForTheAttendeeGetsTheAttendeesCard(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	meeting := f.dayMeeting(t, "Contract review", f.now, f.e.Rep1)
	agent := f.e.AgentFor(t, f.e.Rep1, []ids.UUID{f.e.Team1}, testworkspace.AdminPerms)

	f.leadsWithMeeting(agent, t, "Priya's agent", meeting)
	f.saysMeetingHeld(f.samsAgent, t, "Priya Raman has a meeting here today")
}

func TestAColleaguesMeetingIsOneQuietLineNotAPrepCard(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.dayMeeting(t, "Contract review", f.now, f.e.Rep1)

	f.saysMeetingHeld(f.sam, t, "Priya Raman has a meeting here today")
}

func TestTheMeetingLineGoesBeforeTheLineAboutColleaguesTasks(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.task(t, "Send the revised quote", f.e.Rep1, 1)
	f.dayMeeting(t, "Contract review", f.now, f.e.Rep1)

	f.saysMeetingHeld(f.sam, t, "Priya Raman has a meeting here today")
}

func TestTheReadersOwnWorkRanksAsBeforeWhenOnlyColleaguesAttend(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	own := f.task(t, "Confirm the delivery date", f.e.Rep2, 2)
	f.meetingAt(t, "Contract review", f.now.Add(2*time.Hour), f.e.Rep1)

	f.headlinesOwn(f.sam, t, "Sam", own)
}

func TestSeveralColleaguesAreCounted(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.dayMeeting(t, "Contract review", f.now, f.e.Rep1, f.e.Rep3)

	f.saysMeetingHeld(f.sam, t, "2 colleagues have a meeting here today")
}

func TestAColleagueWhoHasLeftIsNotNamed(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.dayMeeting(t, "Contract review", f.now, f.e.Rep1)
	f.e.WsExec(t, `UPDATE app_user SET archived_at = now() WHERE id = $1`, f.e.Rep1)

	f.saysMeetingHeld(f.sam, t, "A colleague has a meeting here today")
}

func TestAColleaguesMeetingTomorrowDoesNotHideTheReadersOnTheDayAfter(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.meetingAt(t, "Their review", f.now.Add(24*time.Hour), f.e.Rep1)
	mine := f.meetingAt(t, "My review", f.now.Add(48*time.Hour), f.e.Rep2)

	f.leadsWithMeeting(f.sam, t, "Sam", mine)
}

func TestAMeetingInFourDaysDoesNotLead(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	f.meetingAt(t, "Far review", f.now.Add(96*time.Hour), f.e.Rep1, f.e.Rep2)

	f.saysNoMeeting(f.priya, t, "Priya")
	f.saysNoMeeting(f.sam, t, "Sam")
}

func TestACanceledMeetingNeverLeadsAndOneWithNoStatusDoes(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	meeting := f.meetingAt(t, "Contract review", f.now.Add(2*time.Hour), f.e.Rep1)
	f.e.WsExec(t, `UPDATE activity SET meeting_status = 'canceled' WHERE id = $1`, meeting)
	f.saysNoMeeting(f.priya, t, "Priya")
	f.saysNoMeeting(f.sam, t, "Sam")

	f.e.WsExec(t, `UPDATE activity SET meeting_status = NULL WHERE id = $1`, meeting)
	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
}

func TestADateOnlyMeetingLeadsThroughTheEndOfItsDate(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	meeting := f.dayMeeting(t, "Site day", f.now, f.e.Rep1)

	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
}

func TestAMeetingTheReaderMayNotOpenChangesNothingOnTheirCard(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	meeting := f.dayMeeting(t, "Board review", f.now, f.e.Rep1)
	_, err := f.e.Activities.SetAudience(f.e.Admin(), ids.From[ids.ActivityKind](meeting), activities.SetAudienceInput{
		Audience: "selected", Members: []activities.AudienceMember{{SubjectType: "user", SubjectID: f.e.Rep1}},
	})
	if err != nil {
		t.Fatalf("holding the meeting to Priya: %v", err)
	}

	f.saysNoMeeting(f.sam, t, "Sam")
}

func TestNotNowOnTheMeetingShowsTheNextReasonAndLeavesColleaguesAlone(t *testing.T) {
	t.Parallel()
	f := setupOwnWork(t)
	late := f.task(t, "Send the revised quote", f.e.Rep1, 2)
	meeting := f.meetingAt(t, "Contract review", f.now.Add(2*time.Hour), f.e.Rep1, f.e.Rep2)
	f.leadsWithMeeting(f.priya, t, "Priya", meeting)
	cards := f.cards(f.priya, t)

	contact := cards["contact"]
	if err := f.pages.DismissMoment(f.priya, f.contact, contactsapi.DismissContactMomentRequest{
		ClaimKey: contact.ClaimKey, EvidenceFingerprint: contact.EvidenceFingerprint,
	}); err != nil {
		t.Fatalf("setting the meeting aside on the contact: %v", err)
	}
	if err := f.accounts.DismissSuggestion(f.priya, f.company, cards["company"].EvidenceFingerprint, nil); err != nil {
		t.Fatalf("setting the meeting aside on the company: %v", err)
	}

	f.headlinesOwn(f.priya, t, "Priya", late)
	f.leadsWithMeeting(f.sam, t, "Sam", meeting)
}
