// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// Google writes the subject of Gemini's notes mail in the language of the
// account. The notes reach their meeting whatever that language is, whether the
// meeting was synced from a calendar or booked through a public booking link.
// A notes mail that reaches no meeting leaves a row in system_log.

import (
	"fmt"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// notesSubjects is the subject Google gives the notes of one meeting, per account language.
var notesSubjects = map[string]func(title string, sent time.Time) string{
	"English": func(title string, sent time.Time) string {
		return fmt.Sprintf("Notes: “%s” %s", title, sent.Format("Jan 2, 2006"))
	},
	"German": func(title string, sent time.Time) string {
		return fmt.Sprintf("Notizen: „%s“ %s", title, sent.Format("02.01.2006"))
	},
	"Vietnamese": func(title string, sent time.Time) string {
		return fmt.Sprintf("Ghi chú: “%s” %s", title, sent.Format("02/01/2006"))
	},
}

// bookedMeeting writes the meeting a public booking creates: source
// public_booking, the host as its organizer. It goes through the activities
// store as the booking does.
func bookedMeeting(t *testing.T, env captureEnv, title string, start time.Time) ids.UUID {
	t.Helper()
	e := env.e
	ctx := principal.WithActor(readerCtx(e, e.Rep1), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.Rep1.String(), UserID: e.Rep1, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			Objects:  map[string]principal.ObjectGrant{"activity": {Create: true, Read: true}, "contact": {Read: true}},
			RowScope: principal.RowScopeAll,
		},
	})
	host := ids.From[ids.UserKind](e.Rep1)
	logged, _, err := activities.NewStore(e.DB()).LogActivity(ctx, activities.LogActivityInput{
		Kind: "meeting", Subject: &title, OccurredAt: &start, HostUserID: &host, Source: "public_booking",
	})
	if err != nil {
		t.Fatalf("logging the booked meeting: %v", err)
	}
	return ids.UUID(logged.Id)
}

// A booked meeting names its host as a participant with a user id, which is
// what the notes matcher requires of the mailbox owner.
func TestABookedMeetingStampsItsHostAsAParticipantWithAUser(t *testing.T) {
	env := newCaptureEnv(t)
	meeting := bookedMeeting(t, env, meetingTitle, captureNow.Add(-4*time.Hour))

	if got := countRows(t, env.e, `SELECT count(*) FROM activity_participant
		WHERE activity_id = '`+meeting.String()+`' AND user_id = '`+env.e.Rep1.String()+`'`); got != 1 {
		t.Errorf("%d participant rows carry the host's user id, want 1", got)
	}
}

// The notes land as the transcript of a calendar-synced meeting and of a
// booked one, in each language Google writes the subject in.
func TestANotesMailInAnyLanguageLandsOnItsMeeting(t *testing.T) {
	for language, subject := range notesSubjects {
		t.Run("synced meeting, "+language, func(t *testing.T) {
			start := captureNow.Add(-4 * time.Hour)
			w := syncedMeetings(t, map[string]time.Time{"review": start}, meetingTitle)

			sent := start.Add(2 * time.Hour)
			w.env.sync(t, notesMailWithSubject("lang-synced@google.com", subject(meetingTitle, sent), captureOwner, sent, true))

			assertNotesLanded(t, w.env, gcalMeeting(t, w.env.e))
		})
		t.Run("booked meeting, "+language, func(t *testing.T) {
			env := newCaptureEnv(t)
			start := captureNow.Add(-4 * time.Hour)
			meeting := bookedMeeting(t, env, meetingTitle, start)

			sent := start.Add(2 * time.Hour)
			env.sync(t, notesMailWithSubject("lang-booked@google.com", subject(meetingTitle, sent), captureOwner, sent, true))

			assertNotesLanded(t, env, meeting)
		})
	}
}

func assertNotesLanded(t *testing.T, env captureEnv, meeting ids.UUID) {
	t.Helper()
	if got := countRows(t, env.e, `SELECT count(*) FROM activity
		WHERE source_system = 'transcript' AND source = 'capture' AND starts_with(source_id, 'mail:') AND source_activity_id = '`+meeting.String()+`'`); got != 1 {
		t.Errorf("%d notes mail transcripts on the meeting, want 1", got)
	}
}

// A German notes mail for a meeting that does not exist stays held, and says why.
func TestAGermanNotesMailForNoMeetingLeavesATrace(t *testing.T) {
	start := captureNow.Add(-4 * time.Hour)
	w := syncedMeetings(t, map[string]time.Time{"review": start}, "Another meeting")

	sent := start.Add(2 * time.Hour)
	w.env.sync(t, notesMailWithSubject("lang-none@google.com", notesSubjects["German"](meetingTitle, sent), captureOwner, sent, true))

	if got := notesTranscriptCount(t, w.env.e); got != 0 {
		t.Errorf("%d transcripts for a meeting that does not exist, want none", got)
	}
	assertUnmatchedTrace(t, w.env, "lang-none@google.com", activities.NotesMailNoMeeting)
}

// Two meetings share the title, so a German notes mail attaches to neither and
// says that it could not tell them apart.
func TestAGermanNotesMailNamingTwoMeetingsLeavesATrace(t *testing.T) {
	start := captureNow.Add(-5 * time.Hour)
	w := syncedMeetings(t, map[string]time.Time{"review": start, "review2": start.Add(time.Hour)}, meetingTitle)

	sent := start.Add(3 * time.Hour)
	w.env.sync(t, notesMailWithSubject("lang-two@google.com", notesSubjects["German"](meetingTitle, sent), captureOwner, sent, true))

	if got := notesTranscriptCount(t, w.env.e); got != 0 {
		t.Errorf("%d transcripts from a mail that names two meetings, want none", got)
	}
	assertUnmatchedTrace(t, w.env, "lang-two@google.com", activities.NotesMailSeveralMeetings)
}

func assertUnmatchedTrace(t *testing.T, env captureEnv, mailID, reason string) {
	t.Helper()
	if got := countRows(t, env.e, `SELECT count(*) FROM system_log
		WHERE action = 'capture_meeting_notes_mail_unmatched'
		  AND detail->>'source_id' = '`+mailID+`' AND detail->>'reason' = '`+reason+`'`); got != 1 {
		t.Errorf("%d unmatched-notes-mail rows for %s with reason %s, want 1", got, mailID, reason)
	}
}
