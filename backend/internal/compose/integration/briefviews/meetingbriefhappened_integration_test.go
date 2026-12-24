// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package briefviews

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
)

// briefRoom is a room meeting with one contact, and the brief read at now.
type briefRoom struct {
	e       *integration.Env
	contact ids.UUID
	meeting ids.UUID
	now     time.Time
}

func newBriefRoom(t *testing.T, zone string, now, opens time.Time) briefRoom {
	t.Helper()
	e := integration.Setup(t)
	e.WsExec(t, `UPDATE setting SET value = to_jsonb($1::text) WHERE key = 'installation.timezone'`, zone)
	owner := integration.OwnerConn(t)
	contact := e.SeedContact(t, "Ana Roth", &e.Rep1)
	meeting := integration.SeedIDRow(t, owner, `INSERT INTO activity (id, kind, subject, occurred_at, source, captured_by)
		VALUES ($1, 'meeting', 'Cutover review', $2, 'manual', 'human:x')`, opens)
	integration.LinkActivity(t, owner, meeting, "contact", contact)
	seatInRoom(t, owner, e.WS, meeting, contact)
	return briefRoom{e: e, contact: contact, meeting: meeting, now: now}
}

// log records an activity the admin took part in with the room's contact.
func (r briefRoom) log(t *testing.T, kind string, at time.Time, precision string) ids.UUID {
	t.Helper()
	subject := kind + " at " + at.Format(time.RFC3339)
	made, _, err := r.e.Activities.LogActivity(r.e.Admin(), activities.LogActivityInput{
		Kind: kind, Subject: &subject, OccurredAt: &at, OccurredPrecision: precision, Source: "manual",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: r.contact}},
	})
	if err != nil {
		t.Fatalf("logging %s: %v", subject, err)
	}
	return ids.UUID(made.Id)
}

// read is the brief's "since we last spoke" line and its account arc as JSON.
func (r briefRoom) read(t *testing.T) (lastSpoke, arc string) {
	t.Helper()
	brief, err := meetingBriefServiceAt(r.e, r.now).Get(r.e.Admin(), r.meeting)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	for _, section := range brief.Sections {
		if section.Kind == "what_changed" && len(section.Sentences) > 0 {
			lastSpoke = section.Sentences[0].Text
		}
	}
	if brief.Plan == nil {
		t.Fatal("the brief carries no plan, so its arc cannot be read")
	}
	raw, err := json.Marshal(brief.Plan.CompanyArc)
	if err != nil {
		t.Fatal(err)
	}
	return lastSpoke, string(raw)
}

const (
	neverSpoke = "First contact"
	spokeToday = "earlier today"
)

// A day meeting has taken place once its date is over. In Los Angeles its
// stored noon passes at dawn, and it is still not "when we last spoke".
func TestABriefTakesNoDayMeetingDatedTodayAsWhenWeLastSpoke(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 13, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "America/Los_Angeles", now, now.Add(48*time.Hour))
	los, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	day := room.log(t, "meeting", occurredday.AnchorIn(now, los), activities.PrecisionDay)
	// Reported held, so only its date keeps it out of the arc. A writer refuses
	// held on a day entry dated today, so this is a raw row.
	room.e.WsExec(t, `UPDATE activity SET meeting_status = 'held' WHERE id = $1`, day)
	if !occurredday.AnchorIn(now, los).Before(now) {
		t.Fatal("today's anchor is not behind the clock, so this test proves nothing")
	}
	lastSpoke, arc := room.read(t)
	if !strings.HasPrefix(lastSpoke, neverSpoke) {
		t.Errorf("last spoke = %q, but the only conversation is a day meeting whose date is not over", lastSpoke)
	}
	if strings.Contains(arc, day.String()) {
		t.Errorf("the arc cites the day meeting dated today: %s", arc)
	}

	call := room.log(t, "call", now.Add(-30*time.Minute), activities.PrecisionInstant)
	lastSpoke, arc = room.read(t)
	if !strings.Contains(lastSpoke, spokeToday) {
		t.Errorf("last spoke = %q, want the call half an hour ago", lastSpoke)
	}
	if !strings.Contains(arc, call.String()) || strings.Contains(arc, day.String()) {
		t.Errorf("the arc = %s, want the call and not the day meeting", arc)
	}
}

// An internal note is no conversation.
// The brief lists it in no arc and still calls the room a first contact.
func TestABriefCountsNoInternalNoteAsAConversation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 13, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "UTC", now, now.Add(48*time.Hour))
	note := room.log(t, "note", now.Add(-time.Hour), activities.PrecisionInstant)
	lastSpoke, arc := room.read(t)
	if !strings.HasPrefix(lastSpoke, neverSpoke) {
		t.Errorf("last spoke = %q, but the only record is a note", lastSpoke)
	}
	if strings.Contains(arc, note.String()) {
		t.Errorf("the arc cites the note: %s", arc)
	}
}

// Rows the contact page refuses as an exchange are no conversation.
// That holds for the arc, the last-spoke line and the attendee's last touch.
// The rows are a voicemail, a system-sent mail, a newsletter and a note with a participant row.
func TestABriefCountsNoRowTheContactPageRefusesAsAnExchange(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 13, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "UTC", now, now.Add(48*time.Hour))
	at := now.Add(-time.Hour)
	voicemail := room.log(t, "call", at, activities.PrecisionInstant)
	machine := room.log(t, "email", at, activities.PrecisionInstant)
	bulk := room.log(t, "email", at, activities.PrecisionInstant)
	note := room.log(t, "note", at, activities.PrecisionInstant)
	room.e.WsExec(t, `UPDATE activity SET call_outcome = 'voicemail' WHERE id = $1`, voicemail)
	room.e.WsExec(t, `UPDATE activity SET sender_is_machine = true WHERE id = $1`, machine)
	room.e.WsExec(t, `UPDATE activity SET bulk_mail_attested = true WHERE id = $1`, bulk)
	room.e.WsExec(t, `INSERT INTO activity_participant (activity_id, contact_id, role)
		SELECT $1, $2, 'attendee'`, note, room.contact)

	lastSpoke, arc := room.read(t)
	if !strings.HasPrefix(lastSpoke, neverSpoke) {
		t.Errorf("last spoke = %q, but nothing here is an exchange", lastSpoke)
	}
	for name, id := range map[string]ids.UUID{"voicemail": voicemail, "machine mail": machine, "bulk mail": bulk, "note": note} {
		if strings.Contains(arc, id.String()) {
			t.Errorf("the arc cites the %s: %s", name, arc)
		}
	}
	if line := room.attendeeLine(t); !strings.Contains(line, "first time you are meeting them") {
		t.Errorf("attendee = %q, but nothing here is an exchange", line)
	}
}

// A call logged for today's date has happened from the start of that date. In
// Kiritimati its stored noon is a day ahead, and both reads count it already.
func TestABriefCountsADayCallDatedTodayBeforeItsStoredNoon(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 10, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "Pacific/Kiritimati", now, now.Add(72*time.Hour))
	kiritimati, err := time.LoadLocation("Pacific/Kiritimati")
	if err != nil {
		t.Fatal(err)
	}
	if !occurredday.AnchorIn(now, kiritimati).After(now) {
		t.Fatal("today's anchor is not ahead of the clock, so this test proves nothing")
	}
	day := room.log(t, "call", occurredday.AnchorIn(now, kiritimati), activities.PrecisionDay)
	ahead := room.log(t, "call", now.Add(time.Hour), activities.PrecisionInstant)
	lastSpoke, arc := room.read(t)
	if !strings.Contains(lastSpoke, spokeToday) {
		t.Errorf("last spoke = %q, want the day call dated today", lastSpoke)
	}
	if !strings.Contains(arc, day.String()) {
		t.Errorf("the arc = %s, want the day call dated today", arc)
	}
	if strings.Contains(arc, ahead.String()) {
		t.Errorf("the arc cites a call an hour ahead: %s", arc)
	}
}

// attendeeLine is the brief's line for the room's one contact.
func (r briefRoom) attendeeLine(t *testing.T) string {
	t.Helper()
	brief, err := meetingBriefServiceAt(r.e, r.now).Get(r.e.Admin(), r.meeting)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	for _, section := range brief.Sections {
		if section.Kind == activitiesapi.MeetingBriefSectionKindAttendees && len(section.Sentences) == 1 {
			return section.Sentences[0].Text
		}
	}
	t.Fatal("the brief names no attendee")
	return ""
}

// An attendee's last touch has happened by now. A meeting booked for later in
// the week and a day call dated ahead both come before the room. Neither has
// taken place, so the reader still meets the contact for the first time.
func TestABriefTakesNoTouchStillAheadAsAnAttendeesLastTouch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 13, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "UTC", now, now.Add(7*24*time.Hour))
	room.log(t, "meeting", now.Add(48*time.Hour), activities.PrecisionInstant)
	room.log(t, "call", occurredday.Anchor(now.AddDate(0, 0, 3)), activities.PrecisionDay)
	if line := room.attendeeLine(t); !strings.Contains(line, "first time you are meeting them") {
		t.Errorf("attendee = %q, but every touch with them is still ahead", line)
	}

	room.log(t, "call", now.Add(-time.Hour), activities.PrecisionInstant)
	if line := room.attendeeLine(t); !strings.Contains(line, "last spoke today") {
		t.Errorf("attendee = %q, want the call an hour ago", line)
	}
}

// A call that reached nobody is no conversation: a voicemail is not the
// attendee's last touch, and a reached call is.
func TestABriefTakesNoUnreachedCallAsAnAttendeesLastTouch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 13, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "UTC", now, now.Add(7*24*time.Hour))
	voicemail := room.log(t, "call", now.Add(-time.Hour), activities.PrecisionInstant)
	if _, err := integration.OwnerConn(t).Exec(t.Context(), `UPDATE activity SET call_outcome = 'voicemail' WHERE id = $1`, voicemail); err != nil {
		t.Fatal(err)
	}
	if line := room.attendeeLine(t); !strings.Contains(line, "first time you are meeting them") {
		t.Errorf("attendee = %q, but the only call left a voicemail", line)
	}
	reached := room.log(t, "call", now.Add(-2*time.Hour), activities.PrecisionInstant)
	if _, err := integration.OwnerConn(t).Exec(t.Context(), `UPDATE activity SET call_outcome = 'reached' WHERE id = $1`, reached); err != nil {
		t.Fatal(err)
	}
	if line := room.attendeeLine(t); !strings.Contains(line, "last spoke today") {
		t.Errorf("attendee = %q, want the reached call", line)
	}
}

// A past meeting nobody reported held is still a meeting we had, so the reader
// is not meeting the attendee for the first time. A canceled one is no touch.
func TestABriefTakesAnUnreportedPastMeetingAsAnAttendeesLastTouch(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 4, 13, 0, 0, 0, time.UTC)
	room := newBriefRoom(t, "UTC", now, now.Add(7*24*time.Hour))
	met := room.log(t, "meeting", now.Add(-3*time.Hour), activities.PrecisionInstant)
	if line := room.attendeeLine(t); strings.Contains(line, "first time you are meeting them") {
		t.Errorf("attendee = %q, want the unreported past meeting as their last touch", line)
	}
	if _, err := integration.OwnerConn(t).Exec(t.Context(), `UPDATE activity SET meeting_status = 'canceled' WHERE id = $1`, met); err != nil {
		t.Fatal(err)
	}
	if line := room.attendeeLine(t); !strings.Contains(line, "first time you are meeting them") {
		t.Errorf("attendee = %q, but the only earlier meeting was canceled", line)
	}
}
