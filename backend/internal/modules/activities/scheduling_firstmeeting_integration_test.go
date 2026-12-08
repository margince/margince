// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

type prepTask struct {
	id       ids.UUID
	done     bool
	due      time.Time
	assignee ids.UUID
	linked   bool
}

func (f *invitationFixture) prepTaskFor(t *testing.T, meeting ids.UUID) (prepTask, bool) {
	t.Helper()
	var task prepTask
	err := f.env.owner.QueryRow(f.ctx, `SELECT a.id, a.is_done, a.due_at, a.assignee_id,
		EXISTS (SELECT 1 FROM activity_link l WHERE l.activity_id = a.id AND l.entity_type = 'contact' AND l.contact_id = $3)
		FROM activity a WHERE a.source_system = $1 AND a.source_id = $2`,
		provenance.FirstMeetingPrepSource, meeting.String(), ids.UUID(f.request.ContactId)).
		Scan(&task.id, &task.done, &task.due, &task.assignee, &task.linked)
	if errors.Is(err, pgx.ErrNoRows) {
		return task, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return task, true
}

// followGuestChange runs what a guest's move or cancel runs, on the stored row.
func (f *invitationFixture) followGuestChange(t *testing.T, meeting ids.UUID, change string, start time.Time) {
	t.Helper()
	if err := f.store.tx(f.systemCtx(), func(tx pgx.Tx) error {
		row, err := readInvitation(f.systemCtx(), tx, meeting, true)
		if err != nil {
			return err
		}
		row.Appointment.Start = start
		return f.store.keepFirstMeetingPrepTx(f.systemCtx(), tx, row, change)
	}); err != nil {
		t.Fatal(err)
	}
}

func TestAGuestsFirstBookingAsksTheHostToPrepareAndFollowsTheMeeting(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

	task, filed := f.prepTaskFor(t, meeting)
	if !filed {
		t.Fatal("a guest's first booking filed no task to prepare")
	}
	if task.done || !task.due.Equal(f.request.Start) || task.assignee != f.env.rep || !task.linked {
		t.Fatalf("task %+v, want it open, due at the start %v, for the host, on the guest", task, f.request.Start)
	}

	later := f.request.Start.Add(24 * time.Hour)
	f.followGuestChange(t, meeting, GuestMoved, later)
	if moved, _ := f.prepTaskFor(t, meeting); !moved.due.Equal(later) || moved.done {
		t.Fatalf("after the move the task is due %v (done %v), want %v and open", moved.due, moved.done, later)
	}

	f.followGuestChange(t, meeting, GuestCanceled, later)
	if canceled, _ := f.prepTaskFor(t, meeting); !canceled.done {
		t.Fatal("the meeting was canceled and its preparation task stayed open")
	}
}

func TestThePreparationTaskIsWorkOnlyUntilTheMeetingStarts(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)
	task, filed := f.prepTaskFor(t, meeting)
	if !filed {
		t.Fatal("a guest's first booking filed no task to prepare")
	}

	if !f.isCurrentWork(t, task.id, f.request.Start.Add(-time.Hour)) {
		t.Error("the preparation task is not work an hour before the meeting")
	}
	if f.isCurrentWork(t, task.id, f.request.Start.Add(time.Minute)) {
		t.Error("the preparation task is still work after the meeting started")
	}
}

// isCurrentWork asks the task reads' own current-work test of one task.
func (f *invitationFixture) isCurrentWork(t *testing.T, task ids.UUID, asOf time.Time) bool {
	t.Helper()
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	at := arg(task)
	clause := storekit.CurrentTaskClause("a", asOf, "'{}'::jsonb", arg)
	var current bool
	if err := f.env.owner.QueryRow(f.ctx, fmt.Sprintf(`SELECT EXISTS (SELECT 1 FROM activity a WHERE a.id = $%d AND %s)`, at, clause), args...).Scan(&current); err != nil {
		t.Fatal(err)
	}
	return current
}

func TestAGuestWithANameLongerThanALineStillBooksAndGetsATask(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	f.calendar.contacts = map[string]ids.UUID{string(f.request.AttendeeEmail): ids.UUID(f.request.ContactId)}
	f.calendar.contactName = strings.Repeat("Ada ", 6000)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

	task, filed := f.prepTaskFor(t, meeting)
	if !filed {
		t.Fatal("a guest with a long name filed no task to prepare")
	}
	var subject string
	if err := f.env.owner.QueryRow(f.ctx, `SELECT subject FROM activity WHERE id = $1`, task.id).Scan(&subject); err != nil {
		t.Fatal(err)
	}
	if runes := utf8.RuneCountInString(subject); runes > values.TextLineCharacters {
		t.Fatalf("the task subject holds %d characters, want at most one line", runes)
	}
}

func TestAGuestTheHostHasMetFilesNoPreparationTask(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	earlier := f.request.Start.Add(-30 * 24 * time.Hour)
	if _, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: KindMeeting, Subject: new("Earlier call"), Source: "manual", OccurredAt: &earlier,
		Links: []ActivityLinkInput{{EntityType: "contact", EntityID: ids.UUID(f.request.ContactId)}},
	}); err != nil {
		t.Fatal(err)
	}

	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

	if _, filed := f.prepTaskFor(t, meeting); filed {
		t.Fatal("a guest the host already met got a first-meeting task")
	}
}

func TestAMeetingTheHostBooksFilesNoPreparationTask(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting, err := f.store.CreateInvitation(f.ctx, f.request)
	if err != nil {
		t.Fatal(err)
	}

	if _, filed := f.prepTaskFor(t, ids.UUID(meeting.Id)); filed {
		t.Fatal("the host's own booking filed a task to prepare for it")
	}
}

func TestALaterMeetingWithTheGuestDoesNotMakeTheirFirstOneARepeat(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	later := f.request.Start.Add(14 * 24 * time.Hour)
	if _, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: KindMeeting, Subject: new("Follow-up"), Source: "manual", OccurredAt: &later,
		Links: []ActivityLinkInput{{EntityType: "contact", EntityID: ids.UUID(f.request.ContactId)}},
	}); err != nil {
		t.Fatal(err)
	}

	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

	if _, filed := f.prepTaskFor(t, meeting); !filed {
		t.Fatal("a meeting booked after this one made the first meeting count as a repeat")
	}
}

func TestAMeetingBeingCanceledNoLongerCountsAsMet(t *testing.T) {
	t.Parallel()
	for name, parked := range map[string]bool{"on its way": false, "waiting on attention": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newInvitationFixture(t)
			first := f.canceledMeeting(t)
			if parked {
				// The state a cancel the calendar refused too often is left in.
				if err := f.store.tx(f.ctx, func(tx pgx.Tx) error {
					_, err := tx.Exec(f.ctx, `UPDATE meeting_invitation SET status = $2 WHERE activity_id = $1`, first, invitationNeedsAttention)
					return err
				}); err != nil {
					t.Fatal(err)
				}
			}
			f.request.Start, f.request.End = f.request.Start.Add(2*time.Hour), f.request.End.Add(2*time.Hour)

			meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

			if _, filed := f.prepTaskFor(t, meeting); !filed {
				t.Fatal("a meeting being canceled in the calendar made the guest count as met")
			}
		})
	}
}

// canceledMeeting books one meeting, delivers it, and asks the calendar to
// cancel it.
func (f *invitationFixture) canceledMeeting(t *testing.T) ids.UUID {
	t.Helper()
	first, err := f.store.CreateInvitation(f.ctx, f.request)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.store.DeliverInvitations(f.ctx); err != nil {
		t.Fatal(err)
	}
	if first, err = f.store.Invitation(f.ctx, ids.UUID(first.Id)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.ChangeInvitation(f.ctx, ids.UUID(first.Id), crmcontracts.MeetingInvitationChange{Action: crmcontracts.MeetingInvitationChangeActionCancel, Version: first.Version}); err != nil {
		t.Fatal(err)
	}
	return ids.UUID(first.Id)
}

func TestAMoveOrCancelInTheCalendarFollowsThePreparationTask(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)
	if err := f.store.DeliverInvitations(f.ctx); err != nil {
		t.Fatal(err)
	}
	stored := func() invitationRow {
		var row invitationRow
		if err := f.store.tx(f.ctx, func(tx pgx.Tx) error {
			var err error
			row, err = readInvitation(f.ctx, tx, meeting, false)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return row
	}

	later := f.request.Start.Add(time.Hour)
	if err := f.store.reconcileInvitation(f.ctx, stored(), connector.CalendarState{Start: later, End: later.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if moved, _ := f.prepTaskFor(t, meeting); !moved.due.Equal(later) || moved.done {
		t.Fatalf("after the calendar move the task is due %v (done %v), want %v and open", moved.due, moved.done, later)
	}

	if err := f.store.reconcileInvitation(f.ctx, stored(), connector.CalendarState{Canceled: true}); err != nil {
		t.Fatal(err)
	}
	if canceled, _ := f.prepTaskFor(t, meeting); !canceled.done {
		t.Fatal("the meeting was canceled in the calendar and its preparation task stayed open")
	}
}

func TestAMeetingMovedLaterCountsFromItsNewStartBeforeTheCalendarConfirms(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	first := f.book(t)
	start, end := f.request.Start.Add(4*time.Hour), f.request.End.Add(4*time.Hour)
	if _, err := f.store.ChangeInvitation(f.ctx, ids.UUID(first.Id), crmcontracts.MeetingInvitationChange{
		Action: crmcontracts.MeetingInvitationChangeActionReschedule, Version: first.Version, Start: &start, End: &end,
	}); err != nil {
		t.Fatal(err)
	}
	f.request.Start, f.request.End = f.request.Start.Add(2*time.Hour), f.request.End.Add(2*time.Hour)

	meeting := ids.UUID(f.bookThroughThePage(t, invitationIntent{}).Id)

	if _, filed := f.prepTaskFor(t, meeting); !filed {
		t.Fatal("a meeting moved past this booking still counted from its old start")
	}
}

func TestAHostWhoMayNotEditTheGivenAwayTaskStillCancels(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	meeting := f.bookThroughThePage(t, invitationIntent{})
	if err := f.store.DeliverInvitations(f.ctx); err != nil {
		t.Fatal(err)
	}
	task, filed := f.prepTaskFor(t, ids.UUID(meeting.Id))
	if !filed {
		t.Fatal("the first meeting filed no preparation task")
	}
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET assignee_id = $2 WHERE id = $1`, task.id, f.env.other); err != nil {
		t.Fatal(err)
	}
	current, err := f.store.Invitation(f.ctx, ids.UUID(meeting.Id))
	if err != nil {
		t.Fatal(err)
	}
	host := f.env.as(principal.RowScopeOwn)

	if _, err := f.store.ChangeInvitation(host, ids.UUID(meeting.Id), crmcontracts.MeetingInvitationChange{Action: crmcontracts.MeetingInvitationChangeActionCancel, Version: current.Version}); err != nil {
		t.Fatalf("the host's cancel failed on a task they gave away: %v", err)
	}
	if task, _ = f.prepTaskFor(t, ids.UUID(meeting.Id)); !task.done {
		t.Error("the given-away preparation task stayed open after the cancel")
	}
}
