// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A colleague the host adds to a booked meeting in Google joins the booking at
// the next sync of the host's calendar. The colleague's own calendar copy of
// the event merges into it.

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// lateColleague is a booking the host later added a colleague to in Google.
type lateColleague struct {
	bookedMeeting
	colleague calendarColleague
}

// bookedWithColleagueInGoogle books a meeting with the host and a guest. The
// host then adds a colleague with a connected calendar to the event in Google.
func bookedWithColleagueInGoogle(t *testing.T) lateColleague {
	t.Helper()
	b := bookAndDeliver(t)
	mia := addCalendarColleague(t, b.e, b.provider, "mia@example.com", "mia")
	late := lateColleague{bookedMeeting: b, colleague: mia}
	late.setColleagueInGoogle(t, true)
	return late
}

// setColleagueInGoogle adds or removes the colleague on the delivered event.
// The host does the same in Google Calendar.
func (l lateColleague) setColleagueInGoogle(t *testing.T, present bool) {
	t.Helper()
	var event struct {
		Attendees []map[string]any `json:"attendees"`
	}
	if err := json.Unmarshal(l.provider.DeliveredEvent(t, l.invitation), &event); err != nil {
		t.Fatal(err)
	}
	attendees := make([]map[string]any, 0, len(event.Attendees)+1)
	for _, attendee := range event.Attendees {
		if attendee["email"] != l.colleague.email {
			attendees = append(attendees, attendee)
		}
	}
	if present {
		attendees = append(attendees, map[string]any{"email": l.colleague.email, "responseStatus": "needsAction"})
	}
	l.provider.AmendEvent(t, l.invitation, map[string]any{"attendees": attendees})
}

func (l lateColleague) syncColleague(t *testing.T) {
	t.Helper()
	if err := syncCalendarOf(l.e, l.provider, l.after, l.colleague.id, l.colleague.email); err != nil {
		t.Fatalf("syncing %s's calendar: %v", l.colleague.email, err)
	}
}

// listsColleague counts the live attendee rows that name the colleague on the booking.
func (l lateColleague) listsColleague(t *testing.T) int {
	t.Helper()
	return l.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id = $1 AND user_id = $2 AND role = 'attendee'`, l.meeting, l.colleague.id)
}

// Whichever calendar syncs first, the colleague ends on the one booking.
func TestAColleagueAddedInGoogleJoinsTheBooking(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][]string{
		"the colleague, the host, the colleague": {"colleague", "host", "colleague"},
		"the host, then the colleague":           {"host", "colleague"},
		"the host twice":                         {"host", "colleague", "host"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := bookedWithColleagueInGoogle(t)
			for _, who := range order {
				if who == "host" {
					l.syncCalendar(t)
				} else {
					l.syncColleague(t)
				}
			}
			l.requireOneMeeting(t, "after "+name)
			if got := l.listsColleague(t); got != 1 {
				t.Fatalf("the booking lists the colleague %d times, want once", got)
			}
		})
	}
}

// Recording the outcome once leaves nothing asking for an outcome on that event.
func TestAnOutcomeRecordedOnTheMergedBookingClearsTheColleague(t *testing.T) {
	t.Parallel()
	l := bookedWithColleagueInGoogle(t)
	l.syncColleague(t)
	l.syncCalendar(t)
	l.syncColleague(t)
	l.requireOneMeeting(t, "after both calendars synced")
	mustCall(t, l.e, http.MethodPatch, "/v1/activities/"+l.meeting.String(), AnyMap{"meeting_status": "held"}, http.StatusOK, nil)

	for who, seat := range map[string]*apptest.AppEnv{"the host": l.e, "the colleague": l.colleague.env} {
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

// The host removing the colleague in Google takes the colleague off the booking.
func TestAColleagueRemovedInGoogleLeavesTheBooking(t *testing.T) {
	t.Parallel()
	l := bookedWithColleagueInGoogle(t)
	l.syncCalendar(t)
	if got := l.listsColleague(t); got != 1 {
		t.Fatalf("the booking lists the colleague %d times after the host's sync, want once", got)
	}
	l.setColleagueInGoogle(t, false)
	l.syncCalendar(t)
	if got := l.listsColleague(t); got != 0 {
		t.Fatalf("the booking still lists the colleague %d times after the host removed them", got)
	}
}

// A copy that holds its own notes or a different outcome stays a second meeting.
func TestAColleaguesCopyWithItsOwnAnswerStaysApartFromTheBooking(t *testing.T) {
	t.Parallel()
	for name, fields := range map[string]AnyMap{
		"its own notes":     {"meeting_notes": "Mia: they want a pilot."},
		"another outcome":   {"meeting_status": "no_show"},
		"notes and outcome": {"meeting_notes": "Mia: pilot.", "meeting_status": "held"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := bookedWithColleagueInGoogle(t)
			l.syncColleague(t)
			var copyID string
			if err := l.e.Owner.QueryRow(context.Background(), `SELECT id FROM activity WHERE kind = 'meeting' AND archived_at IS NULL AND id <> $1`,
				l.meeting).Scan(&copyID); err != nil {
				t.Fatalf("reading the colleague's copy: %v", err)
			}
			_, copyStart := l.copyOfEvent(t)
			l.restoreCopyStart(t, copyID, l.start)
			mustCall(t, l.colleague.env, http.MethodPatch, "/v1/activities/"+copyID, fields, http.StatusOK, nil)
			l.restoreCopyStart(t, copyID, copyStart)
			mustCall(t, l.e, http.MethodPatch, "/v1/activities/"+l.meeting.String(), AnyMap{"meeting_status": "held", "meeting_notes": "Host notes."}, http.StatusOK, nil)

			l.syncCalendar(t)
			if got := l.liveMeetings(t); got != 2 {
				t.Fatalf("%d live meetings, want the booking and the colleague's copy kept apart", got)
			}
			if got := l.listsColleague(t); got != 1 {
				t.Fatalf("the booking lists the colleague %d times, want once", got)
			}
		})
	}
}

// runLateColleaguesTask runs the data task through the real executor, one
// original a batch, so every original crosses a page boundary.
func (l lateColleague) runLateColleaguesTask(t *testing.T) {
	t.Helper()
	ctx := principal.SystemActing(context.Background(), "system:datatask-test")
	now := clocktest.Now(t)
	task := compose.BookedLateColleaguesDataTask(l.e.Pool)
	task.Steps[0].Limit = 1
	if _, err := l.e.Owner.Exec(ctx, `UPDATE data_task_run SET batch_limit = 1 WHERE task_id = $1`, task.ID); err != nil {
		t.Fatal(err)
	}
	engine, err := datatask.New(l.e.Pool, []datatask.Task{task}, "test",
		func() time.Time { return now }, func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	DrainDataTask(ctx, t, engine, &now, nil)
}

// restoreCopyStart puts a copy at the start given.
func (l lateColleague) restoreCopyStart(t *testing.T, copyID string, start time.Time) {
	t.Helper()
	if _, err := l.e.Owner.Exec(context.Background(), `UPDATE activity SET occurred_at = $1 WHERE id = $2`, start, copyID); err != nil {
		t.Fatal(err)
	}
}

// copyOfEvent answers the colleague's calendar copy and its start.
func (l lateColleague) copyOfEvent(t *testing.T) (string, time.Time) {
	t.Helper()
	var id string
	var start time.Time
	if err := l.e.Owner.QueryRow(context.Background(), `SELECT id, occurred_at FROM activity WHERE kind = 'meeting' AND archived_at IS NULL AND id <> $1`,
		l.meeting).Scan(&id, &start); err != nil {
		t.Fatalf("reading the colleague's copy: %v", err)
	}
	return id, start
}

// A copy of another occurrence of the event, or one holding another meeting
// identity, stays a second meeting although the host's sync adds the colleague.
func TestACopyOfAnotherOccurrenceStaysApartFromTheBooking(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(t *testing.T, l lateColleague, copyID string, start time.Time){
		"a stale occurrence": func(t *testing.T, l lateColleague, copyID string, start time.Time) {
			l.restoreCopyStart(t, copyID, start.Add(-24*time.Hour))
		},
		"another UID": func(t *testing.T, l lateColleague, copyID string, _ time.Time) {
			if _, err := l.e.Owner.Exec(context.Background(), `INSERT INTO activity_identity (identity_kind, identity_key, activity_id, attested_by)
				VALUES ('meeting', 'someone-else@calendar.test/2020-01-01T10:00:00Z', $1, 'test')`, copyID); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := bookedWithColleagueInGoogle(t)
			l.syncColleague(t)
			copyID, start := l.copyOfEvent(t)
			change(t, l, copyID, start)
			l.syncCalendar(t)
			if got := l.liveMeetings(t); got != 2 {
				t.Fatalf("%d live meetings, want the booking and the other occurrence kept apart", got)
			}
			if got := l.listsColleague(t); got != 1 {
				t.Fatalf("the booking lists the colleague %d times, want once", got)
			}
		})
	}
}

// storedLatePair books a meeting, syncs the host's calendar with the colleague
// on the event, and takes the colleague off the booking again. The colleague's
// own sync then files a second meeting, as an earlier release left the pair.
func storedLatePair(t *testing.T) lateColleague {
	t.Helper()
	l := bookedWithColleagueInGoogle(t)
	l.syncCalendar(t)
	if _, err := l.e.Owner.Exec(context.Background(), `DELETE FROM activity_participant WHERE activity_id = $1 AND user_id = $2`, l.meeting, l.colleague.id); err != nil {
		t.Fatal(err)
	}
	if _, err := l.e.Owner.Exec(context.Background(), `DELETE FROM capture_import WHERE activity_id = $1 AND user_id = $2`, l.meeting, l.colleague.id); err != nil {
		t.Fatal(err)
	}
	l.syncColleague(t)
	if got := l.liveMeetings(t); got != 2 {
		t.Fatalf("%d live meetings in the stored state, want the booking and the copy", got)
	}
	return l
}

// The data task merges a pair an earlier release stored, from the original the
// host's calendar stored, and a second run writes nothing.
func TestTheDataTaskMergesAStoredLateColleaguePair(t *testing.T) {
	t.Parallel()
	l := storedLatePair(t)
	l.runLateColleaguesTask(t)
	l.requireOneMeeting(t, "after the data task")
	if got := l.listsColleague(t); got != 1 {
		t.Fatalf("the booking lists the colleague %d times, want once", got)
	}

	audited := l.count(t, `SELECT count(*) FROM audit_log`)
	l.runLateColleaguesTask(t)
	if got := l.count(t, `SELECT count(*) FROM audit_log`); got != audited {
		t.Errorf("a second run wrote %d audit rows", got-audited)
	}
	l.requireOneMeeting(t, "after the second run")
}

// The data task leaves a booking whose stored original is not the host's, whose
// invitation was cancelled, or whose occurrence moved on.
func TestTheDataTaskSkipsABookingItCannotProve(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(t *testing.T) lateColleague{
		"an original the colleague stored": func(t *testing.T) lateColleague {
			l := bookedWithColleagueInGoogle(t)
			l.syncColleague(t)
			return l
		},
		"a cancelled booking": func(t *testing.T) lateColleague {
			l := storedLatePair(t)
			if _, err := l.e.Owner.Exec(context.Background(), `UPDATE meeting_invitation SET status = 'canceled' WHERE activity_id = $1`, l.meeting); err != nil {
				t.Fatal(err)
			}
			return l
		},
		"a booking that moved to another occurrence": func(t *testing.T) lateColleague {
			l := storedLatePair(t)
			if _, err := l.e.Owner.Exec(context.Background(), `UPDATE activity_identity SET identity_key = identity_key || '-moved'
				WHERE activity_id = $1 AND identity_kind = 'meeting'`, l.meeting); err != nil {
				t.Fatal(err)
			}
			return l
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := prepare(t)
			l.runLateColleaguesTask(t)
			if got := l.liveMeetings(t); got != 2 {
				t.Fatalf("%d live meetings after the data task, want both left as they were", got)
			}
			if got := l.listsColleague(t); got != 0 {
				t.Fatalf("the data task added the colleague to the booking %d times", got)
			}
		})
	}
}

// A host with a second Google account still has the booking repaired. The
// second account sorts before the one that stored the original.
func TestTheDataTaskRepairsTheBookingOfAHostWithTwoAccounts(t *testing.T) {
	t.Parallel()
	l := storedLatePair(t)
	if _, err := l.e.Owner.Exec(context.Background(), `INSERT INTO capture_connection (user_id, provider, status, credential_ref, account_label)
		SELECT host_user_id, provider, 'connected', 'vault:test', 'aaron@example.com' FROM meeting_invitation WHERE activity_id = $1`, l.meeting); err != nil {
		t.Fatal(err)
	}
	l.runLateColleaguesTask(t)
	l.requireOneMeeting(t, "after the data task")
	if got := l.listsColleague(t); got != 1 {
		t.Fatalf("the booking lists the colleague %d times, want once", got)
	}
}

// A colleague's copy that moves to another occurrence while the host's sync
// folds copies stays a second meeting. The colleague's sync holds the copy's
// attendee lock while the host's sync lists the copy, then commits the move.
func TestACopyMovedDuringTheHostsSyncStaysApartFromTheBooking(t *testing.T) {
	t.Parallel()
	l := bookedWithColleagueInGoogle(t)
	l.syncColleague(t)
	copyID, _ := l.copyOfEvent(t)
	ctx := context.Background()
	mover, err := freshConnection(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	copyUUID, err := ids.Parse(copyID)
	if err != nil {
		t.Fatal(err)
	}
	if err := storekit.LockMeetingAttendeeWrites(ctx, mover, copyUUID); err != nil {
		t.Fatal(err)
	}
	var moverPID int32
	if err := mover.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&moverPID); err != nil {
		t.Fatal(err)
	}
	synced := make(chan error, 1)
	syncReturned := make(chan struct{})
	go func() {
		defer close(syncReturned)
		synced <- syncCalendarOf(l.e, l.provider, l.after, l.host, bookingAdminEmail)
	}()
	testdb.AwaitQueuedBehind(t, mover, moverPID, 1, syncReturned, "the host's sync")
	if _, err := mover.Exec(ctx, `INSERT INTO activity_identity (identity_kind, identity_key, activity_id, attested_by)
		SELECT identity_kind, identity_key || '-moved', $1, 'test' FROM activity_identity WHERE activity_id = $2 AND identity_kind = 'meeting'`,
		copyID, l.meeting); err != nil {
		t.Fatal(err)
	}
	if err := mover.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-synced; err != nil {
		t.Fatalf("syncing the host's calendar: %v", err)
	}
	if got := l.liveMeetings(t); got != 2 {
		t.Fatalf("%d live meetings, want the booking and the moved copy kept apart", got)
	}
}

// A colleague's copy was archived when the host's sync added the colleague.
// Once it is live again, the host's next sync folds it onto the booking.
func TestACopyRefusedOnceFoldsAtTheHostsNextSync(t *testing.T) {
	t.Parallel()
	l := bookedWithColleagueInGoogle(t)
	l.syncColleague(t)
	copyID, _ := l.copyOfEvent(t)
	l.setCopyArchived(t, copyID, true)
	l.syncCalendar(t)
	if got := l.listsColleague(t); got != 1 {
		t.Fatalf("the booking lists the colleague %d times, want once", got)
	}
	l.setCopyArchived(t, copyID, false)
	l.syncCalendar(t)
	l.requireOneMeeting(t, "after the host's next sync")
}

// setCopyArchived archives or restores a copy, as a member's archive and undo do.
func (l lateColleague) setCopyArchived(t *testing.T, copyID string, archived bool) {
	t.Helper()
	if _, err := l.e.Owner.Exec(context.Background(), `UPDATE activity SET archived_at = CASE WHEN $2 THEN now() END WHERE id = $1`,
		copyID, archived); err != nil {
		t.Fatal(err)
	}
}

// A colleague on the host's first stored copy holds no live calendar copy any
// more. The data task does not add them, because the host may have removed them.
func TestTheDataTaskAddsNoColleagueWithoutALiveCopy(t *testing.T) {
	t.Parallel()
	l := storedLatePair(t)
	copyID, _ := l.copyOfEvent(t)
	l.setCopyArchived(t, copyID, true)
	guests := l.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id = $1`, l.meeting)
	for run := range 2 {
		l.runLateColleaguesTask(t)
		if got := l.listsColleague(t); got != 0 {
			t.Fatalf("run %d added the colleague to the booking %d times", run+1, got)
		}
		if got := l.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id = $1`, l.meeting); got != guests {
			t.Fatalf("run %d left %d guests on the booking, want the %d it had", run+1, got, guests)
		}
	}
}
