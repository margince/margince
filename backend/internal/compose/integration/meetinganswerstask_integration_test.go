// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A meeting with a task's contact closes the task, whatever door the meeting
// came in by, and reopens it when the meeting stops answering. Every case here
// lands or changes the meeting through the production writer. The events that
// writer staged go to the registered handlers.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/workflow"
)

// meetingAnswerFixture is a promise to send an invite to Lena Kunde, held by
// the admin seat as an open commitment task.
type meetingAnswerFixture struct {
	e        *Env
	p        PromiseThread
	task     ids.UUID
	store    *activities.Store
	handlers []workflow.Handler
	seen     int64
	// sink lands calendar meetings as a live calendar pull does, with the
	// mover that applies a reschedule.
	sink *capture.Sink
}

func newMeetingAnswerFixtureWithoutTask(t *testing.T) *meetingAnswerFixture {
	t.Helper()
	e := Setup(t)
	e.GrantRole(t, e.AdminUser, "admin")
	store := e.Activities.WithSchedulingCalendar(compose.SchedulingCalendarForTest(e.Pool))
	return &meetingAnswerFixture{
		e: e, p: e.SeedPromiseThread(t), store: store,
		sink:     e.CalendarSink().WithMeetingMover(activities.MoveCapturedMeetingFor(capture.SeatHoldsActivityTx)),
		handlers: append(activities.FollowUpWorkflows(store), activities.QuietReminderReopenWorkflows(store)...),
	}
}

func newMeetingAnswerFixture(t *testing.T) *meetingAnswerFixture {
	t.Helper()
	f := newMeetingAnswerFixtureWithoutTask(t)
	f.task = f.e.SeedPromiseTask(t, f.p)
	f.deliver(t)
	return f
}

// deliver hands every activity event staged since the last call to the
// handlers registered for its type, as the bus does after the commit.
func (f *meetingAnswerFixture) deliver(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	type staged struct {
		seq      int64
		envelope events.Envelope
	}
	var pending []staged
	err := database.WithTx(ctx, f.e.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT seq, envelope FROM event_outbox
 WHERE seq > $1 AND envelope->>'type' IN ('activity.captured', 'activity.updated') ORDER BY seq`, f.seen)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var one staged
			var raw []byte
			if err := rows.Scan(&one.seq, &raw); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &one.envelope); err != nil {
				return err
			}
			pending = append(pending, one)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatalf("reading the staged events: %v", err)
	}
	system := principal.SystemActing(f.e.Admin(), "system:meeting-answer-test")
	for _, one := range pending {
		f.seen = one.seq
		event := workflow.Event{
			ID: one.envelope.EventID, Type: one.envelope.Type, WorkspaceID: f.e.WS,
			Entity:  datasource.EntityRef{Type: datasource.EntityActivity, ID: one.envelope.Entity.ID},
			Payload: one.envelope.Payload,
		}
		for _, handler := range f.handlers {
			if handler.Spec().Trigger.EventType != event.Type {
				continue
			}
			ok, err := handler.Match(system, event)
			if err != nil {
				t.Fatalf("%s matching %s: %v", handler.Spec().Name, event.Type, err)
			}
			if !ok {
				continue
			}
			plan, err := handler.Plan(system, event)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := handler.Apply(system, event, plan, nil); err != nil {
				t.Fatalf("%s applying %s: %v", handler.Spec().Name, event.Type, err)
			}
		}
	}
}

func (f *meetingAnswerFixture) meeting(event string, at time.Time, seat ids.UUID, guests ...connector.MessageParticipant) CalendarMeeting {
	return CalendarMeeting{Event: event, At: at, Seat: seat, Links: contactRef(f.p.Contact.UUID), Parties: guests}
}

// hosted is a meeting the admin seat organized and synced from its own calendar.
func (f *meetingAnswerFixture) hosted(event string, at time.Time, guests ...connector.MessageParticipant) CalendarMeeting {
	return f.meeting(event, at, f.e.AdminUser, append([]connector.MessageParticipant{organizer(adminAddress)}, guests...)...)
}

func (f *meetingAnswerFixture) lena(response string) connector.MessageParticipant {
	return connector.MessageParticipant{Email: f.p.Address, Role: connector.ParticipantRoleAttendee, Response: response}
}

// The account addresses the harness gives the admin seat and Rep1.
const (
	adminAddress = "d@authz.test"
	rep1Address  = "a@authz.test"
)

// organizer is a colleague's seat named as the event's organizer, by the
// account address the seat signs in with.
func organizer(address string) connector.MessageParticipant {
	return connector.MessageParticipant{Email: address, Role: connector.ParticipantRoleOrganizer, Response: connector.ResponseAccepted}
}

func (f *meetingAnswerFixture) update(t *testing.T, id ids.UUID, in activities.UpdateActivityInput) {
	t.Helper()
	if _, err := f.e.Activities.UpdateActivity(f.e.Admin(), ids.From[ids.ActivityKind](id), in); err != nil {
		t.Fatal(err)
	}
}

func (f *meetingAnswerFixture) isDone(t *testing.T, task ids.UUID) bool {
	t.Helper()
	return f.e.WsCount(t, `SELECT count(*) FROM activity WHERE id = $1 AND is_done`, task) == 1
}

func (f *meetingAnswerFixture) wantDone(t *testing.T, want bool, why string) {
	t.Helper()
	if got := f.isDone(t, f.task); got != want {
		t.Fatalf("%s: task done = %v, want %v", why, got, want)
	}
}

// repTask is a task Rep1 made for the same contact, held by Rep1.
func (f *meetingAnswerFixture) repTask(t *testing.T) ids.UUID {
	t.Helper()
	rep := f.e.As(f.e.Rep1, []ids.UUID{f.e.Team1}, AdminPerms)
	row, _, err := f.e.Activities.LogActivity(rep, activities.LogActivityInput{
		Kind: "task", Subject: new("Invite Lena to a call"), Source: "manual", AssigneeID: new(ids.From[ids.UserKind](f.e.Rep1)),
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.p.Contact.UUID}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f.deliver(t)
	return ids.UUID(row.Id)
}

func TestACalendarCaptureOfAMeetingWithTheContactClosesTheTaskWithAReceiptAndAUserReopenStaysFinal(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	meeting := f.hosted("evt-answers-task", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseNeedsAction))
	id := meeting.CaptureThrough(t, f.e, f.sink)
	f.wantDone(t, false, "before the captured event is read")
	f.deliver(t)
	f.wantDone(t, true, "an invited contact's meeting")
	receipts, err := f.e.Activities.RecentTaskCompletions(f.e.Admin(), clocktest.Now(t).Add(-time.Hour), 10)
	if err != nil || len(receipts) != 1 || receipts[0].ID != f.task || receipts[0].Evidence != activities.EvidenceMeeting ||
		receipts[0].EvidenceID != id || receipts[0].Contact != "Lena Kunde" || !receipts[0].Writable {
		t.Fatalf("receipts=%+v, %v", receipts, err)
	}
	f.update(t, f.task, activities.UpdateActivityInput{IsDone: new(false)})
	meeting.CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, false, "a task the user reopened by hand, after the same meeting synced again")
}

func TestAMeetingMadeInMarginceClosesTheTask(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	at := clocktest.Now(t).Add(72 * time.Hour)
	if _, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
		Kind: "meeting", Subject: new("Call with Lena"), Source: "manual", OccurredAt: &at,
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: f.p.Contact.UUID}},
	}); err != nil {
		t.Fatal(err)
	}
	f.deliver(t)
	f.wantDone(t, true, "a meeting made in Margince")
}

func TestAContactWhoDeclinedThenAcceptsClosesTheTaskThroughTheRosterChange(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	at := clocktest.Now(t).Add(72 * time.Hour)
	f.hosted("evt-answer", at, f.lena(connector.ResponseDeclined)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, false, "a contact who declined")
	f.hosted("evt-answer", at, f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "the same contact accepting")
	f.hosted("evt-answer", at, f.lena(connector.ResponseDeclined)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, false, "the same contact declining after all")
}

func TestAMoveIntoAndOutOfTheWindowClosesAndReopensTheTask(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	f.hosted("evt-move", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "a meeting that starts after the task was made")
	f.hosted("evt-move", clocktest.Now(t).Add(-96*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, false, "the meeting moved to before the task")
	f.hosted("evt-move", clocktest.Now(t).Add(96*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "the meeting moved back to after the task")
}

func TestACalledOffMeetingReopensTheTaskAndRestoringItClosesTheTaskAgain(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	id := f.hosted("evt-restore", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "the booked meeting")
	f.update(t, id, activities.UpdateActivityInput{MeetingStatus: new("canceled")})
	f.deliver(t)
	f.wantDone(t, false, "the called-off meeting")
	f.update(t, id, activities.UpdateActivityInput{MeetingStatus: new("booked")})
	f.deliver(t)
	f.wantDone(t, true, "the restored meeting")
}

func TestTheOrganizerHoldsAMeetingAndAGuestsOwnImportClosesNobodyElsesTask(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	repTask := f.repTask(t)
	f.meeting("evt-organizer", clocktest.Now(t).Add(72*time.Hour), f.e.Rep1,
		organizer(adminAddress), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "the task of the organizer, whose guest's calendar synced the meeting")
	if f.isDone(t, repTask) {
		t.Fatal("the guest's own calendar import closed the guest's task, though the guest did not host the meeting")
	}
}

func TestAnOrganizerLearnedAfterTheFirstImportDecidesWhoseTaskCloses(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	repTask := f.repTask(t)
	at := clocktest.Now(t).Add(72 * time.Hour)
	f.meeting("evt-late-organizer", at, f.e.Rep1, f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, false, "a meeting nobody is known to host")
	if f.isDone(t, repTask) {
		t.Fatal("a guest's import with no organizer closed the guest's task")
	}
	f.meeting("evt-late-organizer", at, f.e.Rep1, organizer(adminAddress), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "the organizer named by a later sync")
	if f.isDone(t, repTask) {
		t.Fatal("naming the organizer closed the guest's task")
	}
}

func TestAMeetingBookedBeforeTheTaskWasMadeClosesItWhenItStartsAfterIt(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixtureWithoutTask(t)
	id := f.hosted("evt-before-task", clocktest.Now(t).Add(96*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.task = f.e.SeedPromiseTask(t, f.p)
	f.wantDone(t, false, "the task made, before its captured event is read")
	f.deliver(t)
	f.wantDone(t, true, "a task made after a meeting that starts after it")
	if f.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1 AND evidence->>'task_answered_by' = $2`, f.task, id.String()) != 1 {
		t.Fatal("the meeting is not the recorded answer of the task")
	}
}

func TestOnlyAMeetingWithTheTasksContactHostedByItsAssigneeAfterItAnswersIt(t *testing.T) {
	t.Parallel()
	for name, build := range map[string]func(f *meetingAnswerFixture, t *testing.T) CalendarMeeting{
		"a meeting with another contact": func(f *meetingAnswerFixture, t *testing.T) CalendarMeeting {
			other := otherContact(t, f.e, "Olga Other", "other@kunde.example")
			guest := connector.MessageParticipant{Email: "other@kunde.example", Role: connector.ParticipantRoleAttendee, Response: connector.ResponseAccepted}
			meeting := f.hosted("evt-other", clocktest.Now(t).Add(72*time.Hour), guest)
			meeting.Links = contactRef(other)
			return meeting
		},
		"a declined guest": func(f *meetingAnswerFixture, t *testing.T) CalendarMeeting {
			return f.hosted("evt-declined", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseDeclined))
		},
		"a meeting starting before the task": func(f *meetingAnswerFixture, t *testing.T) CalendarMeeting {
			return f.hosted("evt-before", clocktest.Now(t).Add(-72*time.Hour), f.lena(connector.ResponseAccepted))
		},
		"a meeting a colleague organized": func(f *meetingAnswerFixture, t *testing.T) CalendarMeeting {
			return f.meeting("evt-hosted", clocktest.Now(t).Add(72*time.Hour), f.e.AdminUser,
				organizer(rep1Address), f.lena(connector.ResponseAccepted))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newMeetingAnswerFixture(t)
			build(f, t).CaptureThrough(t, f.e, f.sink)
			f.deliver(t)
			f.wantDone(t, false, name)
		})
	}
}

func TestADeliveryOfTheSameEventsAgainChangesNothing(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	f.hosted("evt-twice", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	before := f.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1`, f.task)
	f.seen = 0
	f.deliver(t)
	f.wantDone(t, true, "the second delivery")
	if after := f.e.WsCount(t, `SELECT count(*) FROM audit_log WHERE entity_id = $1`, f.task); after != before {
		t.Fatalf("a second delivery wrote %d more audit rows on the task", after-before)
	}
}

func TestAnotherStandingMeetingKeepsTheTaskDoneWhenTheFirstIsCalledOff(t *testing.T) {
	t.Parallel()
	f := newMeetingAnswerFixture(t)
	first := f.hosted("evt-first", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	second := f.hosted("evt-second", clocktest.Now(t).Add(96*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
	f.deliver(t)
	f.wantDone(t, true, "two meetings with the contact")
	f.update(t, first, activities.UpdateActivityInput{MeetingStatus: new("canceled")})
	f.deliver(t)
	f.wantDone(t, true, "the first meeting called off while the second stands")
	f.update(t, second, activities.UpdateActivityInput{MeetingStatus: new("canceled")})
	f.deliver(t)
	f.wantDone(t, false, "both meetings called off")
}

func TestAReplyOfOursKeepsTheTaskDoneWhenTheMeetingThatClosedItIsCalledOff(t *testing.T) {
	t.Parallel()
	for thread, wantDone := range map[string]bool{"thread-listing": true, "thread-after-meeting": false} {
		t.Run(thread, func(t *testing.T) {
			f := newMeetingAnswerFixture(t)
			id := f.hosted("evt-and-reply", clocktest.Now(t).Add(72*time.Hour), f.lena(connector.ResponseAccepted)).CaptureThrough(t, f.e, f.sink)
			f.deliver(t)
			f.wantDone(t, true, "the meeting")
			f.e.LogThreadMail(f.e.Admin(), t, f.p.Contact, thread, f.p.Address, "outbound", clocktest.Now(t))
			f.deliver(t)
			f.update(t, id, activities.UpdateActivityInput{MeetingStatus: new("canceled")})
			f.deliver(t)
			f.wantDone(t, wantDone, "the meeting called off after we wrote to the contact")
		})
	}
}

func TestALeadTaskStaysOpenWhenTheLeadDeclinedTheMeeting(t *testing.T) {
	t.Parallel()
	for response, wantDone := range map[string]bool{connector.ResponseDeclined: false, connector.ResponseAccepted: true} {
		t.Run(response, func(t *testing.T) {
			f := newMeetingAnswerFixtureWithoutTask(t)
			name, address := "Lea Lead", "lea@lead.example"
			lead, _, err := f.e.Contacts.CreateLead(f.e.Admin(), contacts.CreateLeadInput{FullName: &name, Email: &address, Source: "manual"})
			if err != nil {
				t.Fatal(err)
			}
			row, _, err := f.e.Activities.LogActivity(f.e.Admin(), activities.LogActivityInput{
				Kind: "task", Subject: new("Call Lea"), Source: "manual", AssigneeID: new(ids.From[ids.UserKind](f.e.AdminUser)),
				Links: []activities.ActivityLinkInput{{EntityType: "lead", EntityID: ids.UUID(lead.Id)}},
			})
			if err != nil {
				t.Fatal(err)
			}
			f.task = ids.UUID(row.Id)
			f.deliver(t)
			meeting := f.hosted("evt-lead", clocktest.Now(t).Add(72*time.Hour),
				connector.MessageParticipant{Email: address, Role: connector.ParticipantRoleAttendee, Response: response})
			meeting.Links = []datasource.EntityRef{{Type: "lead", ID: ids.UUID(lead.Id)}}
			meeting.CaptureThrough(t, f.e, f.sink)
			f.deliver(t)
			f.wantDone(t, wantDone, "a lead who answered "+response)
		})
	}
}

func contactRef(contact ids.UUID) []datasource.EntityRef {
	return []datasource.EntityRef{{Type: "contact", ID: contact}}
}

func otherContact(t *testing.T, e *Env, name, email string) ids.UUID {
	t.Helper()
	created, err := e.Contacts.CreateContact(e.Admin(), contacts.CreateContactInput{
		FullName: name, Source: "manual", Emails: []contacts.ContactEmailInput{{Email: email, EmailType: "work", IsPrimary: true}},
	})
	if err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	return ids.UUID(created.Id)
}
