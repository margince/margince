// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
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
