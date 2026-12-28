// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A meeting booked with a colleague before the booking wrote the colleague's
// address was stored twice once the colleague's calendar synced it. The
// data task merges each such pair into the booking, unless that would lose
// something one of the two holds.

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// storedTwice is a booked meeting and the second meeting the colleague's
// calendar filed for it, as an earlier release stored the pair.
type storedTwice struct {
	bookedTeam
	copyID ids.UUID
}

// bookedMeetingStoredTwice books a meeting with one colleague, takes the
// colleague's address off the booking as an earlier booking left it, and syncs
// the colleague's calendar. The calendar's copy is moved into the past, as the
// booking is, so both ask for an outcome.
func bookedMeetingStoredTwice(t *testing.T) storedTwice {
	t.Helper()
	pair := storedTwice{bookedTeam: bookThroughTeamLink(t, false, "mia")}
	colleague := pair.colleagues[0]
	if _, err := pair.e.Owner.Exec(context.Background(), `UPDATE activity_participant SET address = NULL, address_domain_folded = NULL
		WHERE activity_id = $1 AND user_id = $2`, pair.meeting, colleague.id); err != nil {
		t.Fatalf("restoring the attendee row an earlier booking wrote: %v", err)
	}
	pair.syncColleague(t, colleague)
	if got := pair.liveMeetings(t); got != 2 {
		t.Fatalf("%d live meetings after the colleague's sync, want the booking and the calendar's copy", got)
	}
	if err := pair.e.Owner.QueryRow(context.Background(), `SELECT id FROM activity WHERE kind = 'meeting' AND archived_at IS NULL AND id <> $1`,
		pair.meeting).Scan(&pair.copyID); err != nil {
		t.Fatalf("reading the calendar's copy: %v", err)
	}
	if _, err := pair.e.Owner.Exec(context.Background(), `UPDATE activity SET occurred_at = $1 WHERE id = $2`, pair.start, pair.copyID); err != nil {
		t.Fatalf("moving the calendar's copy into the past: %v", err)
	}
	return pair
}

// runBookedMeetingsTask runs the data task through the real executor.
func (p storedTwice) runBookedMeetingsTask(t *testing.T) {
	t.Helper()
	ctx := principal.SystemActing(context.Background(), "system:datatask-test")
	now := clocktest.Now(t)
	engine, err := datatask.New(p.e.Pool, []datatask.Task{compose.BookedMeetingsDataTask(p.e.Pool)}, "test",
		func() time.Time { return now }, func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	DrainDataTask(ctx, t, engine, &now, nil)
}

// patchOn writes fields on a meeting as the seat.
func (p storedTwice) patchOn(t *testing.T, seat *apptest.AppEnv, meeting ids.UUID, fields AnyMap) {
	t.Helper()
	if status := seat.Call(t, http.MethodPatch, "/v1/activities/"+meeting.String(), fields, nil, nil); status != http.StatusOK {
		t.Fatalf("PATCH %s %v → %d", meeting, fields, status)
	}
}

// requireMerged fails unless the booking is the one live meeting.
func (p storedTwice) requireMerged(t *testing.T) {
	t.Helper()
	p.requireOneMeeting(t, "after the data task")
}

// requireAudited fails unless an audit row on the booking names the copy the
// work came from.
func (p storedTwice) requireAudited(t *testing.T) {
	t.Helper()
	if got := p.count(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'activity' AND entity_id = $1
		AND evidence->>'folded_from' = $2`, p.meeting, p.copyID.String()); got == 0 {
		t.Error("no audit row on the booking names the copy it took work from")
	}
}

// requireUntouched fails unless both meetings are still live.
func (p storedTwice) requireUntouched(t *testing.T) {
	t.Helper()
	if got := p.liveMeetings(t); got != 2 {
		t.Fatalf("%d live meetings after the data task, want both left as they were", got)
	}
}

func (p storedTwice) auditRows(t *testing.T) int {
	t.Helper()
	return p.count(t, `SELECT count(*) FROM audit_log WHERE entity_id IN ($1, $2)`, p.meeting, p.copyID)
}

func (p storedTwice) read(t *testing.T, column string) string {
	t.Helper()
	var value *string
	if err := p.e.Owner.QueryRow(context.Background(), `SELECT `+column+` FROM activity WHERE id = $1`, p.meeting).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value == nil {
		return ""
	}
	return *value
}

// The outcome, the notes or a transcript the colleague's copy holds land on the
// booking, and a second run changes nothing.
func TestTheDataTaskMergesWhatTheCalendarCopyHoldsIntoTheBooking(t *testing.T) {
	t.Parallel()
	for name, work := range map[string]func(t *testing.T, p storedTwice) (check func(t *testing.T)){
		"the outcome": func(t *testing.T, p storedTwice) func(*testing.T) {
			p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_status": "held"})
			return func(t *testing.T) {
				p.requireAudited(t)
				if got := p.read(t, "meeting_status"); got != "held" {
					t.Errorf("the booking's outcome is %q, want held", got)
				}
			}
		},
		"the notes": func(t *testing.T, p storedTwice) func(*testing.T) {
			p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_notes": "Mia: they want a pilot."})
			return func(t *testing.T) {
				p.requireAudited(t)
				if got := p.read(t, "meeting_notes"); got != "Mia: they want a pilot." {
					t.Errorf("the booking's notes are %q, want the copy's", got)
				}
			}
		},
		"the same notes on both": func(t *testing.T, p storedTwice) func(*testing.T) {
			p.patchOn(t, p.e, p.meeting, AnyMap{"meeting_notes": "A pilot."})
			p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_notes": "A pilot."})
			return func(t *testing.T) {
				if got := p.read(t, "meeting_notes"); got != "A pilot." {
					t.Errorf("the booking's notes are %q, want the shared notes", got)
				}
			}
		},
		"a transcript": func(t *testing.T, p storedTwice) func(*testing.T) {
			var transcript struct {
				ID string `json:"id"`
			}
			var answer json.RawMessage
			if status := p.e.Call(t, http.MethodPost, "/v1/activities", AnyMap{
				"kind": "meeting", "subject": "Intro call", "body": "Anna: hello.\nMia: hello.\n",
				"source_system": "transcript", "source": "manual", "records_meeting_id": p.copyID.String(),
			}, nil, &answer); status != http.StatusCreated {
				t.Fatalf("filing the transcript on the copy → %d %s", status, answer)
			}
			if err := json.Unmarshal(answer, &transcript); err != nil {
				t.Fatal(err)
			}
			return func(t *testing.T) {
				p.requireAudited(t)
				if got := p.count(t, `SELECT count(*) FROM activity WHERE id = $1 AND source_activity_id = $2 AND archived_at IS NULL`,
					transcript.ID, p.meeting); got != 1 {
					t.Errorf("the transcript does not point at the booking")
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := bookedMeetingStoredTwice(t)
			check := work(t, p)
			p.runBookedMeetingsTask(t)
			p.requireMerged(t)
			check(t)
			if got := p.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id = $1 AND user_id = $2 AND address = $3`,
				p.meeting, p.colleagues[0].id, p.colleagues[0].email); got != 1 {
				t.Errorf("the booking lists the colleague's address %d times, want once", got)
			}

			audited := p.auditRows(t)
			p.runBookedMeetingsTask(t)
			if got := p.auditRows(t); got != audited {
				t.Errorf("a second run wrote %d audit rows", got-audited)
			}
			p.requireMerged(t)
		})
	}
}

// A pair that holds two different outcomes, two different sets of notes or two
// audiences stays as it is.
func TestTheDataTaskLeavesAPairThatHoldsTwoAnswers(t *testing.T) {
	t.Parallel()
	for name, work := range map[string]func(t *testing.T, p storedTwice){
		"two outcomes": func(t *testing.T, p storedTwice) {
			p.patchOn(t, p.e, p.meeting, AnyMap{"meeting_status": "no_show"})
			p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_status": "held"})
		},
		"two sets of notes": func(t *testing.T, p storedTwice) {
			p.patchOn(t, p.e, p.meeting, AnyMap{"meeting_notes": "A pilot."})
			p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_notes": "A purchase."})
		},
		"two audiences": func(t *testing.T, p storedTwice) {
			if _, err := p.e.Owner.Exec(context.Background(), `UPDATE activity SET audience = 'participants' WHERE id = $1`, p.copyID); err != nil {
				t.Fatalf("narrowing the copy's audience: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := bookedMeetingStoredTwice(t)
			work(t, p)
			p.runBookedMeetingsTask(t)
			p.requireUntouched(t)
		})
	}
}

// A copy that took the booking's meeting identity, because the colleague's
// sync came first, folds onto the booking too.
func TestTheDataTaskFoldsACopyThatHoldsTheBookingsIdentity(t *testing.T) {
	t.Parallel()
	p := bookedMeetingStoredTwice(t)
	if _, err := p.e.Owner.Exec(context.Background(), `UPDATE activity_identity SET activity_id = $1
		WHERE activity_id = $2 AND identity_kind = 'meeting'`, p.copyID, p.meeting); err != nil {
		t.Fatalf("giving the copy the identity the booking held: %v", err)
	}
	p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_status": "held"})
	p.runBookedMeetingsTask(t)

	p.requireMerged(t)
	if got := p.read(t, "meeting_status"); got != "held" {
		t.Errorf("the booking's outcome is %q, want held", got)
	}
	if got := p.count(t, `SELECT count(*) FROM activity_identity WHERE activity_id = $1 AND identity_kind = 'meeting'`, p.meeting); got != 1 {
		t.Errorf("the booking holds %d meeting identities, want the one it took from the copy", got)
	}
}

// attachNotesToBooking gives the booking internal notes, so it holds content a
// new reader of the booking could read.
func (p storedTwice) attachNotesToBooking(t *testing.T) {
	t.Helper()
	p.patchOn(t, p.e, p.meeting, AnyMap{"meeting_notes": "The booking's own notes."})
}

// A copy filed under another record, or with an internal attendee the booking
// lacks, would show the booking's notes to new readers. Such a pair stays apart.
func TestTheDataTaskLeavesACopyThatWouldWidenWhoReadsTheBooking(t *testing.T) {
	t.Parallel()
	for name, widen := range map[string]func(t *testing.T, p storedTwice){
		"a link the booking lacks": func(t *testing.T, p storedTwice) {
			contact := createdRecord(t, p.e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Other Buyer"})
			if _, err := p.e.Owner.Exec(context.Background(), `INSERT INTO activity_link (activity_id, entity_type, contact_id)
				VALUES ($1, 'contact', $2)`, p.copyID, contact); err != nil {
				t.Fatalf("filing the copy under another contact: %v", err)
			}
		},
		"an internal attendee the booking lacks": func(t *testing.T, p storedTwice) {
			member := createdRecord(t, p.e, "/v1/users", AnyMap{"email": "extra@example.com", "display_name": "Extra", "role": "rep"})
			if _, err := p.e.Owner.Exec(context.Background(), `INSERT INTO activity_participant (activity_id, user_id, role, address)
				VALUES ($1, $2, 'attendee', 'extra@example.com')`, p.copyID, member); err != nil {
				t.Fatalf("adding an attendee to the copy: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := bookedMeetingStoredTwice(t)
			p.attachNotesToBooking(t)
			widen(t, p)
			p.runBookedMeetingsTask(t)
			p.requireUntouched(t)
			if got := p.read(t, "meeting_notes"); got != "The booking's own notes." {
				t.Errorf("the booking's notes are %q after the task", got)
			}
		})
	}
}

// A copy that another module still points at stays live, so no obligation is
// left on an archived meeting.
func TestTheDataTaskLeavesACopyAnotherModulesRowStillPointsAt(t *testing.T) {
	t.Parallel()
	p := bookedMeetingStoredTwice(t)
	p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_status": "held"})
	if _, err := p.e.Owner.Exec(context.Background(), `INSERT INTO task_explanation (user_id, activity_id, fingerprint, payload, generated_by)
		VALUES ($1, $2, 'f', '{}', 'deterministic'), ($1, $3, 'f', '{}', 'deterministic')`, p.colleagues[0].id, p.copyID, p.meeting); err != nil {
		t.Fatalf("writing a reader's explanation on both meetings: %v", err)
	}
	p.runBookedMeetingsTask(t)
	p.requireUntouched(t)
	if got := p.read(t, "meeting_status"); got == "held" {
		t.Error("the booking took an outcome although the copy was left live")
	}
}

// The carried outcome keeps the time and actor of the copy's own transition.
// A report as of an earlier week then still counts the meeting there.
func TestTheDataTaskKeepsWhenTheCopyWasHeld(t *testing.T) {
	t.Parallel()
	p := bookedMeetingStoredTwice(t)
	p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_status": "held"})
	var original time.Time
	var actor string
	if err := p.e.Owner.QueryRow(context.Background(), `UPDATE activity_meeting_history SET effective_at = effective_at - interval '10 days'
		WHERE activity_id = $1 AND status = 'held' RETURNING effective_at, actor`, p.copyID).Scan(&original, &actor); err != nil {
		t.Fatalf("dating the copy's held transition to an earlier week: %v", err)
	}
	p.runBookedMeetingsTask(t)
	p.requireMerged(t)

	var at time.Time
	var heldBy string
	if err := p.e.Owner.QueryRow(context.Background(), `SELECT effective_at, actor FROM activity_meeting_history
		WHERE activity_id = $1 AND status = 'held'`, p.meeting).Scan(&at, &heldBy); err != nil {
		t.Fatalf("reading the booking's held transition: %v", err)
	}
	if !at.Equal(original) || heldBy != actor {
		t.Errorf("the booking was held at %s by %s, want %s by %s as the copy was", at, heldBy, original, actor)
	}
}

// A copy that holds another UID, an old start of a rescheduled booking, or only
// the same event id is another meeting. It stays as it is.
func TestTheDataTaskLeavesACopyThatIsNotTheBookingsCurrentOccurrence(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"another uid", "an old rescheduled start"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := bookedMeetingStoredTwice(t)
			p.patchOn(t, p.colleagues[0].env, p.copyID, AnyMap{"meeting_status": "held"})
			var current string
			if err := p.e.Owner.QueryRow(context.Background(), `SELECT identity_key FROM activity_identity
				WHERE activity_id = $1 AND identity_kind = 'meeting'`, p.meeting).Scan(&current); err != nil {
				t.Fatalf("reading the identity the booking holds: %v", err)
			}
			var stale string
			switch name {
			case "another uid":
				stale = "someone-else@calendar.test/" + current[strings.LastIndex(current, "/")+1:]
			default:
				stale = current[:strings.LastIndex(current, "/")+1] + "2020-01-01T10:00:00Z"
			}
			if _, err := p.e.Owner.Exec(context.Background(), `UPDATE activity_identity SET activity_id = $1, identity_key = $3
				WHERE activity_id = $2 AND identity_kind = 'meeting'`, p.copyID, p.meeting, stale); err != nil {
				t.Fatalf("giving the copy another identity: %v", err)
			}
			if _, err := p.e.Owner.Exec(context.Background(), `UPDATE activity SET source_id = (SELECT receipt->>'event_id' FROM meeting_invitation WHERE activity_id = $2),
				source_system = (SELECT provider FROM meeting_invitation WHERE activity_id = $2) WHERE id = $1`, p.copyID, p.meeting); err != nil {
				t.Fatalf("giving the copy the booking's event id: %v", err)
			}
			p.runBookedMeetingsTask(t)
			p.requireUntouched(t)
		})
	}
}
