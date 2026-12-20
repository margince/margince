// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (f *invitationFixture) handTask(t *testing.T, subject, entityType string, record ids.UUID) ids.UUID {
	t.Helper()
	task, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: "task", Subject: &subject, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](f.env.rep)),
		Links: []ActivityLinkInput{{EntityType: entityType, EntityID: record}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(task.Id)
}

func (f *invitationFixture) colleagueTask(t *testing.T, record ids.UUID) ids.UUID {
	t.Helper()
	colleague := ids.NewV7()
	if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO app_user (id, email, display_name) VALUES ($1,$2,'Colleague')`, colleague, "colleague-"+colleague.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	task, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: "task", Subject: new("Colleague's task"), Source: "manual", AssigneeID: new(ids.From[ids.UserKind](colleague)),
		Links: []ActivityLinkInput{{EntityType: "contact", EntityID: record}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(task.Id)
}

func (f *invitationFixture) taskIsDone(t *testing.T, task ids.UUID) bool {
	t.Helper()
	var done bool
	if err := f.env.owner.QueryRow(f.ctx, `SELECT is_done FROM activity WHERE id=$1`, task).Scan(&done); err != nil {
		t.Fatal(err)
	}
	return done
}

func (f *invitationFixture) seedLead(t *testing.T, email string) ids.UUID {
	t.Helper()
	lead := ids.NewV7()
	if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO lead (id, full_name, email, status, source, captured_by, owner_id)
 VALUES ($1,'Lead A',$3,'new','manual','human:test',$2)`, lead, f.env.rep, email); err != nil {
		t.Fatal(err)
	}
	return lead
}

func (f *invitationFixture) bookThroughThePage(t *testing.T, intent invitationIntent) crmcontracts.MeetingInvitation {
	t.Helper()
	host, err := schedulingHost(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	door := principal.SystemActing(f.ctx, "system:public_booking")
	intent.DescriptionFromBooker = true
	meeting, err := f.store.reserveAndQueueInvitation(door, host, f.request, intent)
	if err != nil {
		t.Fatal(err)
	}
	return meeting
}

func (f *invitationFixture) systemCtx() context.Context {
	return principal.SystemActing(f.ctx, "system:test")
}

func TestABookingOnlyFinishesOutreachAndMeetingTasks(t *testing.T) {
	t.Parallel()
	for _, kind := range []crmcontracts.TaskType{
		crmcontracts.TaskTypeReply, crmcontracts.TaskTypeReachOut, crmcontracts.TaskTypeMeet,
		crmcontracts.TaskTypeReview, crmcontracts.TaskTypeDecide, crmcontracts.TaskTypeDo,
	} {
		t.Run(string(kind), func(t *testing.T) {
			f := newInvitationFixture(t)
			lead := f.seedLead(t, "guest@example.test")
			task, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
				Kind: "task", Subject: new(string(kind)), TaskType: &kind, Source: "manual", AssigneeID: new(ids.From[ids.UserKind](f.env.rep)),
				Links: []ActivityLinkInput{{EntityType: "lead", EntityID: lead}},
			})
			if err != nil {
				t.Fatal(err)
			}
			f.bookThroughThePage(t, invitationIntent{Lead: ids.From[ids.LeadKind](lead)})
			id := ids.UUID(task.Id)
			want := kind == crmcontracts.TaskTypeReachOut || kind == crmcontracts.TaskTypeMeet
			if got := f.taskIsDone(t, id); got != want {
				t.Errorf("booking left %s done=%t, want %t", kind, got, want)
			}
		})
	}
}

func TestABookingThroughThePageClosesTheOpenTasksOnTheBookedLead(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	lead := f.seedLead(t, "guest@example.test")
	other := f.seedLead(t, "other@example.test")
	mine := f.handTask(t, "Send Lead A the booking link again", "lead", lead)
	elsewhere := f.handTask(t, "Another lead", "lead", other)
	finished := f.handTask(t, "Already finished", "lead", lead)
	if _, err := f.store.UpdateActivity(f.ctx, ids.From[ids.ActivityKind](finished), UpdateActivityInput{IsDone: new(true)}); err != nil {
		t.Fatal(err)
	}
	meeting := f.bookThroughThePage(t, invitationIntent{Lead: ids.From[ids.LeadKind](lead)})
	after := f.handTask(t, "Prepare the demo", "lead", lead)

	if !f.taskIsDone(t, mine) {
		t.Fatal("the user's own task stayed open after the lead booked")
	}
	if f.taskIsDone(t, elsewhere) || f.taskIsDone(t, after) {
		t.Fatal("a task on another record, or created after the booking, was closed")
	}
	actor, _ := principal.Actor(f.ctx)
	actor.Permissions.Objects["lead"] = principal.ObjectGrant{Read: true}
	receipts, err := f.store.RecentTaskCompletions(principal.WithActor(f.ctx, actor), clocktest.Now(t).Add(-time.Hour), 10)
	if err != nil || len(receipts) != 1 || receipts[0].ID != mine || receipts[0].Evidence != EvidenceBooking || receipts[0].Contact != "Lead A" || receipts[0].EvidenceID != ids.UUID(meeting.Id) {
		t.Fatalf("receipts=%+v, %v", receipts, err)
	}

	if _, err := f.store.UpdateActivity(f.ctx, ids.From[ids.ActivityKind](mine), UpdateActivityInput{IsDone: new(false)}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.tx(f.systemCtx(), func(tx pgx.Tx) error {
		n, err := f.store.CloseTasksAnsweredByBookingTx(f.systemCtx(), tx, ids.From[ids.ActivityKind](ids.UUID(meeting.Id)), ids.From[ids.UserKind](f.env.rep), []ActivityLinkInput{{EntityType: "lead", EntityID: lead}})
		if n != 0 {
			t.Fatalf("a second pass over the same booking closed %d tasks", n)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if f.taskIsDone(t, mine) || f.taskIsDone(t, after) {
		t.Fatal("the booking closed a task again after the user's Undo, or one created after it")
	}
}

func TestABookingThroughThePageClosesTheOpenTasksOnTheBookedContactOnly(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	contact := ids.UUID(f.request.ContactId)
	mine := f.handTask(t, "Call the guest", "contact", contact)
	colleagues := f.colleagueTask(t, contact)
	minted := ids.NewV7()
	if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO activity (id, kind, subject, occurred_at, due_at, source, captured_by, assignee_id)
 VALUES ($1,'task','Review qualification',now(),now()+interval '1 day','system','system',$2)`, minted, f.env.rep); err != nil {
		t.Fatal(err)
	}
	if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO activity_link (activity_id, entity_type, contact_id) VALUES ($1,'contact',$2)`, minted, contact); err != nil {
		t.Fatal(err)
	}
	f.bookThroughThePage(t, invitationIntent{})
	if f.taskIsDone(t, minted) {
		t.Fatal("a task Margince made was closed by the user-made-task rule")
	}
	if !f.taskIsDone(t, mine) {
		t.Fatal("the user's own task on the booked contact stayed open")
	}
	if f.taskIsDone(t, colleagues) {
		t.Fatal("an anonymous booking closed another user's task")
	}
}

func TestABookingMadeByTheUserClosesNoTask(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	mine := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
	if _, err := f.store.CreateInvitation(f.ctx, f.request); err != nil {
		t.Fatal(err)
	}
	if f.taskIsDone(t, mine) {
		t.Fatal("a meeting the user booked closed a task")
	}
}

func TestABookingLeavesAmbiguousTasksOpenEvenOnSingleTaskReplay(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	contact := ids.UUID(f.request.ContactId)
	first := f.handTask(t, "Call the guest", "contact", contact)
	second := f.handTask(t, "Send the deck", "contact", contact)
	f.bookThroughThePage(t, invitationIntent{})
	for _, id := range []ids.UUID{first, second} {
		if n, err := f.store.CloseTaskAnsweredByMeetings(f.systemCtx(), ids.From[ids.ActivityKind](id)); err != nil || n != 0 || f.taskIsDone(t, id) {
			t.Fatalf("booking picked a task on replay: %d, %v", n, err)
		}
	}
}

func TestACanceledBookingReopensTheTasksItClosedUnlessTheUserTouchedThem(t *testing.T) {
	t.Parallel()
	for _, edited := range []bool{false, true} {
		f := newInvitationFixture(t)
		mine := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
		meeting := f.bookThroughThePage(t, invitationIntent{})
		if !f.taskIsDone(t, mine) {
			t.Fatal("booking left the only task open")
		}
		if edited {
			for _, done := range []bool{false, true} {
				if _, err := f.store.UpdateActivity(f.ctx, ids.From[ids.ActivityKind](mine), UpdateActivityInput{IsDone: &done}); err != nil {
					t.Fatal(err)
				}
			}
		}
		if n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), ids.From[ids.ActivityKind](ids.UUID(meeting.Id))); err != nil || n != 0 {
			t.Fatalf("a booking still standing reopened %d tasks: %v", n, err)
		}
		if _, err := f.store.ChangeInvitation(f.ctx, ids.UUID(meeting.Id), crmcontracts.MeetingInvitationChange{Action: "cancel", Version: meeting.Version}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET meeting_status='canceled' WHERE id=$1`, ids.UUID(meeting.Id)); err != nil {
			t.Fatal(err)
		}
		n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), ids.From[ids.ActivityKind](ids.UUID(meeting.Id)))
		want := 1
		if edited {
			want = 0
		}
		if err != nil || n != want || f.taskIsDone(t, mine) != edited {
			t.Fatalf("edited=%t: reopened %d tasks: %v", edited, n, err)
		}
	}
}

type readOnlyHost struct{ *invitationCalendar }

func (readOnlyHost) HostMayWrite(context.Context, pgx.Tx, ids.UserID, string, ids.UUID) (bool, error) {
	return false, nil
}

func TestABookingOnARecordTheHostCannotWriteClosesNothing(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	mine := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
	f.store = f.store.WithSchedulingCalendar(readOnlyHost{f.calendar})
	f.bookThroughThePage(t, invitationIntent{})
	if f.taskIsDone(t, mine) {
		t.Fatal("a booking closed the host's task on a record the host may not write")
	}
}

// A meeting keeps a task done only where it could close the task itself. One
// on a record the host may no longer write does not.
func TestAMeetingOnARecordTheHostMayNotWriteKeepsNoTaskDone(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	contact := ids.UUID(f.request.ContactId)
	mine := f.handTask(t, "Call the guest", "contact", contact)
	booked := f.bookThroughThePage(t, invitationIntent{})
	at := clocktest.Now(t).Add(72 * time.Hour)
	if _, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: "meeting", Subject: new("Follow-up call"), Source: "manual", OccurredAt: &at,
		Links: []ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	}); err != nil {
		t.Fatal(err)
	}
	if !f.taskIsDone(t, mine) {
		t.Fatal("the booking left the task open")
	}
	f.store = f.store.WithSchedulingCalendar(readOnlyHost{f.calendar})
	n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), f.cancelBooking(t, booked))
	if err != nil || n != 1 || f.taskIsDone(t, mine) {
		t.Fatalf("the cancel reopened %d tasks (%v); want the task open, as the other meeting could not have closed it", n, err)
	}
}

func TestACanceledBookingLeavesATaskTheHostWroteToSince(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	mine := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
	meeting := f.bookThroughThePage(t, invitationIntent{})
	if _, err := f.store.UpdateActivity(f.ctx, ids.From[ids.ActivityKind](mine), UpdateActivityInput{Subject: new("Call the guest tomorrow")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET meeting_status='canceled' WHERE id=$1`, ids.UUID(meeting.Id)); err != nil {
		t.Fatal(err)
	}
	if n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), ids.From[ids.ActivityKind](ids.UUID(meeting.Id))); err != nil || n != 0 {
		t.Fatalf("reopened %d tasks the host edited: %v", n, err)
	}
	if !f.taskIsDone(t, mine) {
		t.Fatal("the cancel reopened a task the host had edited")
	}
}

func (f *invitationFixture) cancelBooking(t *testing.T, meeting crmcontracts.MeetingInvitation) ids.ActivityID {
	t.Helper()
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET meeting_status='canceled' WHERE id=$1`, ids.UUID(meeting.Id)); err != nil {
		t.Fatal(err)
	}
	return ids.From[ids.ActivityKind](ids.UUID(meeting.Id))
}

func TestACanceledBookingLeavesATaskALaterAnswerClosedAgain(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	mine := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
	canceled := f.cancelBooking(t, f.bookThroughThePage(t, invitationIntent{}))
	if n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), canceled); err != nil || n != 1 {
		t.Fatalf("the cancel reopened %d tasks: %v", n, err)
	}
	if err := f.store.tx(f.systemCtx(), func(tx pgx.Tx) error {
		_, err := f.store.completeAnswerTx(f.systemCtx(), tx, ids.From[ids.ActivityKind](ids.NewV7()), mine, UpdateActivityInput{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), canceled); err != nil || n != 0 {
		t.Fatalf("a second pass over the old cancel reopened %d tasks: %v", n, err)
	}
	if !f.taskIsDone(t, mine) {
		t.Fatal("the old cancel reopened a task a later answer had closed")
	}
}

// The host's edit holds the task's row lock while the reopen waits on it, then
// commits. The reopen must see that edit and leave the task done.
func TestACanceledBookingLeavesATaskTheHostEditsWhileTheReopenWaits(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	mine := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
	canceled := f.cancelBooking(t, f.bookThroughThePage(t, invitationIntent{}))
	var reopened int
	var reopenErr error
	returned := make(chan struct{})
	if err := f.store.tx(f.ctx, func(tx pgx.Tx) error {
		if _, err := updateActivityInTx(f.ctx, tx, ids.From[ids.ActivityKind](mine), UpdateActivityInput{Subject: new("Call the guest tomorrow")}); err != nil {
			return err
		}
		var holder int32
		if err := tx.QueryRow(f.ctx, `SELECT pg_backend_pid()`).Scan(&holder); err != nil {
			return err
		}
		go func() {
			defer close(returned)
			reopened, reopenErr = f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), canceled)
		}()
		testdb.AwaitQueuedBehind(t, tx, holder, 1, returned, "the reopen")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	<-returned
	if reopenErr != nil || reopened != 0 {
		t.Fatalf("the reopen behind the host's edit reopened %d tasks: %v", reopened, reopenErr)
	}
	if !f.taskIsDone(t, mine) {
		t.Fatal("the cancel reopened a task the host edited while it waited")
	}
}

func (f *invitationFixture) buyerRequest(t *testing.T, subject string, contact ids.UUID) ids.UUID {
	t.Helper()
	mail, _, err := f.store.LogActivity(f.ctx, LogActivityInput{
		Kind: "email", Subject: &subject, Body: new("Can we talk before 11:00?"), Direction: new("inbound"), Source: "manual",
		Links: []ActivityLinkInput{{EntityType: "contact", EntityID: contact}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return ids.UUID(mail.Id)
}

func (f *invitationFixture) sentFrom(t *testing.T, request ids.UUID, address string) {
	t.Helper()
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET counterparty_email=$2 WHERE id=$1`, request, address); err != nil {
		t.Fatal(err)
	}
}

func (f *invitationFixture) settlementOf(t *testing.T, request ids.UUID) (verdict, by string) {
	t.Helper()
	err := f.env.owner.QueryRow(f.ctx, `SELECT verdict, decided_by FROM activity_request_settlement WHERE request_activity_id=$1`, request).Scan(&verdict, &by)
	if err != nil && err != pgx.ErrNoRows {
		t.Fatal(err)
	}
	return verdict, by
}

func TestABookingThroughThePageSettlesNoRequest(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	contact := ids.UUID(f.request.ContactId)
	asked := f.buyerRequest(t, "Call me back", contact)
	f.sentFrom(t, asked, string(f.request.AttendeeEmail))
	meeting := f.bookThroughThePage(t, invitationIntent{})

	if verdict, _ := f.settlementOf(t, asked); verdict != "" {
		t.Fatalf("a booking that proved only an address settled a request: %q", verdict)
	}
	if err := f.store.tx(f.ctx, func(tx pgx.Tx) error {
		sources, err := HomeSourcesTx(f.ctx, tx, []ids.UUID{ids.UUID(meeting.Id)})
		if got := sources[ids.UUID(meeting.Id)]; err != nil || !got.BookedByBuyer || got.CreatedAt.IsZero() {
			t.Fatalf("the booked meeting reads as %+v (%v), want a booking by the buyer with its time", got, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestARestrictedBookingCannotSettleAnOpenTaskOnReplay(t *testing.T) {
	t.Parallel()
	f := newInvitationFixture(t)
	task := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
	f.restrictForReplay(t, task)
	meeting := f.bookThroughThePage(t, invitationIntent{})
	if f.taskIsDone(t, task) {
		t.Fatal("the booking closed a restricted task")
	}
	f.restrictForReplay(t, ids.UUID(meeting.Id))
	task = f.handTask(t, "Call the guest again", "contact", ids.UUID(f.request.ContactId))
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET created_at=created_at - interval '1 day' WHERE id=$1`, task); err != nil {
		t.Fatal(err)
	}
	if n, err := f.store.CloseTaskAnsweredByMeetings(f.systemCtx(), ids.From[ids.ActivityKind](task)); err != nil || n != 0 || f.taskIsDone(t, task) {
		t.Fatalf("a restricted booking closed %d tasks on replay: %v", n, err)
	}
}

func (f *invitationFixture) restrictForReplay(t *testing.T, id ids.UUID) {
	t.Helper()
	if _, err := f.env.owner.Exec(f.ctx, `INSERT INTO activity_retention_evidence (activity_id, basis, qualified_at, decided_by_name, reason)
 VALUES ($1, 'controller_pin', now(), 'Controller', 'Statutory hold')`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET retention_class='commercial_correspondence', retention_class_at=now(), archived_at=now(),
 restricted_at=now(), restricted_reason='statutory retention', restricted_until=now()+interval '6 years' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
}

func TestCancelingABookingCannotUndoRestrictedWork(t *testing.T) {
	t.Parallel()
	for _, holdTask := range []bool{false, true} {
		f := newInvitationFixture(t)
		task := f.handTask(t, "Call the guest", "contact", ids.UUID(f.request.ContactId))
		meeting := f.bookThroughThePage(t, invitationIntent{})
		held := ids.UUID(meeting.Id)
		if holdTask {
			held = task
		}
		if _, err := f.env.owner.Exec(f.ctx, `UPDATE activity SET meeting_status='canceled' WHERE id=$1`, ids.UUID(meeting.Id)); err != nil {
			t.Fatal(err)
		}
		f.restrictForReplay(t, held)
		if n, err := f.store.ReopenTasksAnsweredByMeeting(f.systemCtx(), ids.From[ids.ActivityKind](ids.UUID(meeting.Id))); err != nil || n != 0 || !f.taskIsDone(t, task) {
			t.Fatalf("restricted task=%v, reopened=%d: %v", holdTask, n, err)
		}
	}
}
