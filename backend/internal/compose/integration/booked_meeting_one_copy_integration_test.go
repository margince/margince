// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A meeting booked in Margince is one meeting for every colleague on it,
// whichever calendar syncs it. The booking, the delivery, each colleague's
// calendar sync and the Google OAuth connections run through the composed
// paths; only Google's hosts are fakes.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// calendarColleague is a colleague with a signed-in seat and a connected
// Google calendar.
type calendarColleague struct {
	id    ids.UUID
	email string
	env   *apptest.AppEnv
}

// addCalendarColleague adds a rep whose Google calendar is the account email
// and whose own booking page reads it, so a team link may name them.
func addCalendarColleague(t *testing.T, e *apptest.AppEnv, provider *apptest.BookingProvider, email, name string) calendarColleague {
	t.Helper()
	password := "booked-copy-" + name + "-password"
	member := createdRecord(t, e, "/v1/users", AnyMap{"email": email, "display_name": name, "role": "rep"})
	apptest.SetPasswordByLink(t, e, member, password)
	seat := e.AsSecondSeat(t, email, password)
	provider.SetCalendar(email)
	apptest.EnableGoogleBookingPageOn(t, seat, email, name)
	provider.SetCalendar(bookingAdminEmail)
	if err := parkCalendarSyncs(e, clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	id, err := ids.Parse(member)
	if err != nil {
		t.Fatal(err)
	}
	return calendarColleague{id: id, email: email, env: seat}
}

// bookedTeam is a meeting a guest booked through a team link, delivered to the
// host's calendar.
type bookedTeam struct {
	bookedMeeting
	colleagues []calendarColleague
	deliver    func()
}

// teamLinkSlug names the colleagues on a new team link of the host, has each of
// them confirm, and answers the link's public slug.
func teamLinkSlug(t *testing.T, e *apptest.AppEnv, colleagues []calendarColleague) string {
	t.Helper()
	members := make([]string, 0, len(colleagues))
	for _, colleague := range colleagues {
		members = append(members, colleague.id.String())
	}
	link := nameOnLink(t, e, "", members...)
	for _, colleague := range colleagues {
		mustCall(t, colleague.env, http.MethodPut, "/v1/scheduling/team-links/"+link+"/answer", AnyMap{"state": "confirmed"}, http.StatusNoContent, nil)
	}
	var slug string
	if err := e.Owner.QueryRow(context.Background(), `SELECT slug FROM booking_page WHERE id = $1`, link).Scan(&slug); err != nil {
		t.Fatalf("reading the team link's slug: %v", err)
	}
	return slug
}

// bookThroughTeamLink books a meeting through a team link naming one colleague
// per name, as an anonymous guest, and delivers it. The meeting is moved into
// the past, as the days passing would, unless it stays ahead for a reschedule.
func bookThroughTeamLink(t *testing.T, stayAhead bool, names ...string) bookedTeam {
	t.Helper()
	e, provider, deliver := openBookingPage(t)
	team := bookedTeam{deliver: deliver}
	for _, name := range names {
		team.colleagues = append(team.colleagues, addCalendarColleague(t, e, provider, name+"@example.com", name))
	}
	invitation := bookOnPage(t, e, teamLinkSlug(t, e, team.colleagues), deliver)
	if stayAhead {
		team.bookedMeeting = bookedMeeting{e: e, provider: provider, invitation: invitation, after: clocktest.Now(t).UTC()}
		if err := e.Owner.QueryRow(context.Background(), `SELECT activity_id, host_user_id FROM meeting_invitation WHERE activity_id = $1`,
			invitation).Scan(&team.meeting, &team.host); err != nil {
			t.Fatalf("reading the booked meeting: %v", err)
		}
		return team
	}
	team.bookedMeeting = heldBooking(t, e, provider, invitation)
	return team
}

// syncColleague syncs one colleague's calendar, as that colleague reads it.
func (b bookedTeam) syncColleague(t *testing.T, who calendarColleague) {
	t.Helper()
	if err := syncCalendarOf(b.e, b.provider, b.after, who.id, who.email); err != nil {
		t.Fatalf("syncing %s's calendar: %v", who.email, err)
	}
}

// liveMeetings counts the workspace's live meetings, a transcript not among
// them: it records a meeting and is not one.
func (b bookedMeeting) liveMeetings(t *testing.T) int {
	t.Helper()
	return b.count(t, `SELECT count(*) FROM activity WHERE kind = 'meeting' AND archived_at IS NULL
		AND source_system IS DISTINCT FROM 'transcript'`)
}

// requireOneMeeting fails unless one live meeting exists and it is the booking.
func (b bookedMeeting) requireOneMeeting(t *testing.T, when string) {
	t.Helper()
	if got := b.liveMeetings(t); got != 1 {
		t.Fatalf("%d live meetings %s, want the booking alone", got, when)
	}
	if got := b.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND archived_at IS NULL`, b.meeting); got != 1 {
		t.Fatalf("the booking is no longer the live meeting %s", when)
	}
}

// A booking through a team link with two colleagues stays one live meeting
// whichever calendar syncs it first, and repeated syncs keep it at one.
func TestATeamBookingSyncedByEveryCalendarStaysOneMeeting(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][]string{
		"the host first":        {"host", "mia", "noah"},
		"the colleagues first":  {"noah", "mia", "host"},
		"a colleague then host": {"mia", "host", "noah"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := bookThroughTeamLink(t, false, "mia", "noah")
			syncs := map[string]func(){
				"host": func() { b.syncCalendar(t) },
				"mia":  func() { b.syncColleague(t, b.colleagues[0]) },
				"noah": func() { b.syncColleague(t, b.colleagues[1]) },
			}
			for round := range 2 {
				for _, who := range order {
					syncs[who]()
					b.requireOneMeeting(t, fmt.Sprintf("after %s synced, round %d", who, round+1))
				}
			}
		})
	}
}

// googleEventTimes is the start and end of a Google Calendar event as the provider spells them.
type googleEventTimes struct {
	Start googleEventTime `json:"start"`
	End   googleEventTime `json:"end"`
}

//nolint:tagliatelle // Google Calendar defines this JSON key.
type googleEventTime struct {
	DateTime time.Time `json:"dateTime"`
}

// A colleague's calendar never retimes or renames the booking, whether it
// renames the event or moves it.
func TestAColleaguesCalendarNeverMovesOrRenamesTheBooking(t *testing.T) {
	t.Parallel()
	b := bookThroughTeamLink(t, false, "mia")
	var delivered googleEventTimes
	if err := json.Unmarshal(b.provider.DeliveredEvent(t, b.invitation), &delivered); err != nil {
		t.Fatal(err)
	}
	requireBookingAsBooked := func(when string) {
		t.Helper()
		var subject string
		var start time.Time
		if err := b.e.Owner.QueryRow(context.Background(), `SELECT coalesce(subject, ''), occurred_at FROM activity WHERE id = $1`, b.meeting).Scan(&subject, &start); err != nil {
			t.Fatal(err)
		}
		if subject != b.subject || !start.Equal(b.start) {
			t.Errorf("the colleague's calendar changed the booking to %q at %s %s, want %q at %s", subject, start, when, b.subject, b.start)
		}
	}

	b.provider.AmendEvent(t, b.invitation, map[string]any{"summary": "Renamed by a colleague"})
	b.syncColleague(t, b.colleagues[0])
	b.requireOneMeeting(t, "after the colleague's calendar renamed the event")
	requireBookingAsBooked("after the rename")

	moved := func(at time.Time) map[string]any {
		return map[string]any{"dateTime": at.Add(time.Hour).Format(time.RFC3339), "timeZone": "UTC"}
	}
	b.provider.AmendEvent(t, b.invitation, map[string]any{"start": moved(delivered.Start.DateTime), "end": moved(delivered.End.DateTime)})
	b.syncColleague(t, b.colleagues[0])
	requireBookingAsBooked("after the move")
}

// A colleague whose calendar holds a meeting booked with nobody of theirs gets
// no meeting from it. A seat that is not on the booking stays out.
func TestASeatNotOnTheBookingDoesNotJoinIt(t *testing.T) {
	t.Parallel()
	b := bookThroughTeamLink(t, false, "mia")
	outsider := addCalendarColleague(t, b.e, b.provider, "olga@example.com", "olga")
	b.syncColleague(t, outsider)

	if got := b.liveMeetings(t); got != 2 {
		t.Fatalf("%d live meetings after a seat that is not on the booking synced the event, want the booking and that seat's own", got)
	}
	var capturedBy string
	if err := b.e.Owner.QueryRow(context.Background(), `SELECT coalesce(captured_by, '') FROM activity WHERE kind = 'meeting'
		AND archived_at IS NULL AND id <> $1`, b.meeting).Scan(&capturedBy); err != nil {
		t.Fatal(err)
	}
	if want := "connector:gcal:" + outsider.id.String(); capturedBy != want {
		t.Errorf("the second meeting is stamped %q, want the outsider's own %q", capturedBy, want)
	}
}

// A colleague a host invites by hand to a meeting booked in Margince joins it
// the way a team link's colleague does.
func TestAColleagueInvitedByHandJoinsTheBooking(t *testing.T) {
	t.Parallel()
	e, provider, deliver := openBookingPage(t)
	colleague := addCalendarColleague(t, e, provider, "mia@example.com", "mia")
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{
		"source": "manual", "full_name": "Edge Contact",
		"emails": []AnyMap{{"email": "edge@buyer.example", "email_type": "work", "is_primary": true}},
	})
	start := nextMonday().Add(time.Hour)
	var booked struct {
		ID string `json:"id"`
	}
	var answer json.RawMessage
	if status := e.Call(t, http.MethodPost, "/v1/scheduling/invitations", AnyMap{
		"contact_id": contact, "attendee_email": "edge@buyer.example", "attendee_emails": []string{colleague.email},
		"start": start, "end": start.Add(30 * time.Minute), "subject": "Intro call", "location": "", "description": "",
		"links": []AnyMap{{"entity_type": "contact", "entity_id": contact}},
	}, nil, &answer); status != http.StatusAccepted && status != http.StatusCreated {
		t.Fatalf("booking the invitation by hand → %d %s", status, answer)
	}
	if err := json.Unmarshal(answer, &booked); err != nil {
		t.Fatal(err)
	}
	deliver()
	b := bookedTeam{bookedMeeting: heldBooking(t, e, provider, booked.ID), colleagues: []calendarColleague{colleague}, deliver: deliver}

	b.syncColleague(t, colleague)
	b.requireOneMeeting(t, "after the colleague invited by hand synced")
}

// A colleague's calendar that syncs the event in the moment between Google
// taking it and Margince recording the receipt files its own meeting. The
// delivery then settles on the booking, which takes that meeting in.
func TestASyncBeforeDeliverySettlesFoldsIntoTheBooking(t *testing.T) {
	t.Parallel()
	e, provider, deliver := openBookingPage(t)
	colleague := addCalendarColleague(t, e, provider, "mia@example.com", "mia")
	slug := teamLinkSlug(t, e, []calendarColleague{colleague})
	var synced error
	provider.AfterNextCreate(func() {
		synced = syncCalendarOf(e, provider, clocktest.Now(t).UTC(), colleague.id, colleague.email)
	})
	invitation := bookOnPage(t, e, slug, deliver)
	if synced != nil {
		t.Fatalf("syncing the colleague's calendar before the delivery settled: %v", synced)
	}

	b := heldBooking(t, e, provider, invitation)
	b.requireOneMeeting(t, "after the delivery settled over the colleague's earlier sync")
	var holder ids.UUID
	if err := e.Owner.QueryRow(context.Background(), `SELECT activity_id FROM activity_identity WHERE identity_kind = 'meeting' AND activity_id = $1`, b.meeting).Scan(&holder); err != nil {
		t.Fatalf("the booking holds no meeting identity: %v", err)
	}
	if err := syncCalendarOf(e, provider, b.after, colleague.id, colleague.email); err != nil {
		t.Fatalf("syncing the colleague's calendar again: %v", err)
	}
	b.requireOneMeeting(t, "after the colleague synced again")
}

// A booking the host rescheduled is still one meeting for a colleague's sync.
func TestARescheduledBookingStaysOneMeetingForAColleaguesCalendar(t *testing.T) {
	t.Parallel()
	b := bookThroughTeamLink(t, true, "mia")
	var version int
	if err := b.e.Owner.QueryRow(context.Background(), `SELECT version FROM meeting_invitation WHERE activity_id = $1`, b.meeting).Scan(&version); err != nil {
		t.Fatal(err)
	}
	start := nextMonday().Add(25 * time.Hour)
	mustCall(t, b.e, http.MethodPatch, "/v1/scheduling/invitations/"+b.meeting.String(), AnyMap{
		"action": "reschedule", "version": version, "start": start, "end": start.Add(30 * time.Minute),
	}, http.StatusAccepted, nil)
	b.deliver()

	b.syncColleague(t, b.colleagues[0])
	b.requireOneMeeting(t, "after the colleague synced the rescheduled event")
}

// Recording the outcome once clears the meeting for the host and for every
// colleague on it.
func TestAnOutcomeRecordedOnceClearsEveryColleague(t *testing.T) {
	t.Parallel()
	b := bookThroughTeamLink(t, false, "mia", "noah")
	b.syncCalendar(t)
	for _, colleague := range b.colleagues {
		b.syncColleague(t, colleague)
	}
	if _, err := b.e.Owner.Exec(context.Background(), `UPDATE activity SET occurred_at = $1 WHERE kind = 'meeting'`, b.start); err != nil {
		t.Fatalf("moving every meeting into the past: %v", err)
	}
	mustCall(t, b.e, http.MethodPatch, "/v1/activities/"+b.meeting.String(), AnyMap{"meeting_status": "held"}, http.StatusOK, nil)

	seats := map[string]*apptest.AppEnv{"the host": b.e, "mia": b.colleagues[0].env, "noah": b.colleagues[1].env}
	for who, seat := range seats {
		var meeting meetingOutcomeRead
		mustCall(t, seat, http.MethodGet, "/v1/activities/"+b.meeting.String(), nil, http.StatusOK, &meeting)
		if meeting.AwaitingOutcome {
			t.Errorf("the meeting still asks %s for its outcome", who)
		}
		var listed struct {
			Data []meetingOutcomeRead `json:"data"`
		}
		mustCall(t, seat, http.MethodGet, "/v1/activities?kind=meeting&limit=50", nil, http.StatusOK, &listed)
		for _, row := range listed.Data {
			if row.AwaitingOutcome {
				t.Errorf("%s still has a meeting awaiting its outcome", who)
			}
		}
	}
}

// A transcript or notes Doc attached to the event lands on the booking
// whichever calendar brings it.
func TestADocAttachedToTheEventLandsOnTheBookingFromAColleaguesCalendar(t *testing.T) {
	t.Parallel()
	b := bookThroughTeamLink(t, false, "mia")
	b.attach(t, bookedDriveFile(bookedTranscriptFileID, "Intro call - Transcript"))
	b.syncColleague(t, b.colleagues[0])

	b.requireOneMeeting(t, "after the colleague synced the event carrying the Doc")
	if got := b.liveDocLinks(t); got != 1 {
		t.Fatalf("%d document links on the booking, want 1", got)
	}
}
