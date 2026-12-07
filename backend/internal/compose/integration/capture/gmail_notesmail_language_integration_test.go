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

// The notes land as the transcript of a calendar-synced meeting in each
// language Google writes the subject in. The public booking path has its own
// test beside the booking one.
func TestANotesMailInAnyLanguageLandsOnItsMeeting(t *testing.T) {
	t.Parallel()
	for language, subject := range notesSubjects {
		t.Run(language, func(t *testing.T) {
			start := captureNow.Add(-4 * time.Hour)
			w := syncedMeetings(t, map[string]time.Time{"review": start}, meetingTitle)

			sent := start.Add(2 * time.Hour)
			w.env.sync(t, notesMailWithSubject("lang-synced@google.com", subject(meetingTitle, sent), captureOwner, sent, true))

			assertNotesLanded(t, w.env, gcalMeeting(t, w.env.e))
		})
	}
}

// Meetings of one recurring series share a title. The date in the subject says
// which one the notes are about, and a mail that arrives days late still finds
// the older meeting.
func TestTheSubjectDatePicksAmongMeetingsOfOneTitle(t *testing.T) {
	t.Parallel()
	older, newer := captureNow.Add(-76*time.Hour), captureNow.Add(-4*time.Hour)
	for name, test := range map[string]struct {
		named, sent time.Time
		want        string
	}{
		"the newer meeting on its day":      {newer, newer.Add(2 * time.Hour), "newer"},
		"the older meeting named days late": {older, captureNow, "older"},
	} {
		t.Run(name, func(t *testing.T) {
			w := syncedMeetings(t, map[string]time.Time{"older": older, "newer": newer}, meetingTitle)

			w.env.sync(t, notesMailWithSubject("lang-date@google.com", notesSubjects["German"](meetingTitle, test.named), captureOwner, test.sent, true))

			var recorded string
			if err := w.env.e.Owner.QueryRow(t.Context(), `SELECT m.source_id FROM activity t JOIN activity m ON m.id = t.source_activity_id
				WHERE t.source_system = 'transcript' AND starts_with(t.source_id, 'mail:')`).Scan(&recorded); err != nil {
				t.Fatalf("reading the meeting the notes landed on: %v", err)
			}
			if recorded != test.want {
				t.Errorf("notes landed on the %q meeting, want %q", recorded, test.want)
			}
		})
	}
}

// A date Google writes in a form that cannot be read leaves the time the mail
// was sent to pick the meeting.
func TestASubjectWithoutAReadableDateFallsBackToTheDayOfTheMail(t *testing.T) {
	t.Parallel()
	start := captureNow.Add(-4 * time.Hour)
	w := syncedMeetings(t, map[string]time.Time{"review": start}, meetingTitle)

	sent := start.Add(2 * time.Hour)
	w.env.sync(t, notesMailWithSubject("lang-nodate@google.com", "Notizen: \u201e"+meetingTitle+"\u201c 11/12/2026", captureOwner, sent, true))

	assertNotesLanded(t, w.env, gcalMeeting(t, w.env.e))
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
	t.Parallel()
	start := captureNow.Add(-4 * time.Hour)
	w := syncedMeetings(t, map[string]time.Time{"review": start}, "Another meeting")

	sent := start.Add(2 * time.Hour)
	w.env.sync(t, notesMailWithSubject("lang-none@google.com", notesSubjects["German"](meetingTitle, sent), captureOwner, sent, true))

	if got := notesTranscriptCount(t, w.env.e); got != 0 {
		t.Errorf("%d transcripts for a meeting that does not exist, want none", got)
	}
	assertUnmatchedTrace(t, w.env, "lang-none@google.com", activities.NotesMailNoMeeting)
}

// Two meetings share the title and the date, so a German notes mail attaches to neither and
// says that it could not tell them apart.
func TestAGermanNotesMailNamingTwoMeetingsLeavesATrace(t *testing.T) {
	t.Parallel()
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
