// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// pastTheHorizon is well beyond the compiled ninety days a workspace with too
// few answers to measure its own horizon falls back to.
var pastTheHorizon = requestInstant.AddDate(0, 0, 200)

// asSeat binds one seat at all row scope with every activity grant, the shape a
// rep taking or editing a request needs.
func (e *loadEnv) asSeat(user ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: principal.HumanIDPrefix + user.String(), UserID: user,
		Permissions: principal.Permissions{
			Objects: map[string]principal.ObjectGrant{
				"activity": {Read: true, Create: true, Update: true, Delete: true},
				"contact":  {Read: true}, "deal": {Read: true}, "company": {Read: true}, "lead": {Read: true},
			},
			RowScope: principal.RowScopeAll,
		},
	})
}

func (e *loadEnv) waitingAt(ctx context.Context, t *testing.T, asOf time.Time) map[ids.UUID]bool {
	t.Helper()
	rows, err := NewStore(database.BindTo(e.pool, ids.From[ids.WorkspaceKind](e.ws))).WaitingReplies(ctx, asOf)
	if err != nil {
		t.Fatalf("reading who is waiting: %v", err)
	}
	out := map[ids.UUID]bool{}
	for _, row := range rows {
		out[row.ActivityID] = true
	}
	return out
}

// A classified request ages out like any other wait, and so does one only the
// system filed a reminder for; one a human took stays.
func TestOnlyAHumanKeepsARequestPastTheHorizon(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	colleague := e.asSeat(e.other)
	reminded := seedEmailRequest(t, e, "Please confirm the date", "meeting", OwedVerdictAsksUs)
	if err := storeKnowing(e).CaptureEmailRequests(asClassifier(e), requestInstant.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if e.waitingAt(colleague, t, pastTheHorizon)[reminded] {
		t.Fatal("a reminder only the system wrote kept its request past the horizon")
	}
	id := seedEmailRequest(t, e, "Please send the contract", "commitment", OwedVerdictAsksUs)

	if e.waitingAt(colleague, t, pastTheHorizon)[id] {
		t.Fatal("a request nobody holds is still daily work 200 days later")
	}
	request := LogActivityInput{Kind: "task", Source: "manual", RequestActivityID: &id}
	held, _, err := storeKnowing(e).LogActivity(e.asSeat(e.rep), request)
	if err != nil {
		t.Fatalf("taking the request: %v", err)
	}
	if e.waitingAt(colleague, t, pastTheHorizon)[id] {
		t.Fatal("a human-held request reappeared as a colleague's wait")
	}
	assertCurrentHeldRequest(t, e, ids.UUID(held.Id))
}

// Mail on an open deal ages out too: the deal's own risk lane speaks for a
// silent deal, so the reply queue need not hold its history forever.
func TestMailOnAnOpenDealAgesOut(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	pipeline, stage, deal := ids.NewV7(), ids.NewV7(), ids.NewV7()
	e.exec(t, `INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
	e.exec(t, `INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`, stage, pipeline)
	e.exec(t, `INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Aged renewal', 'open', $2, $3, $4, 'manual', 'system')`, deal, e.rep, pipeline, stage)
	activity := e.seedWait(t, "Old question on the deal", "deal_id", deal)
	e.directlyTo(t, activity, e.rep)
	e.exec(t, `UPDATE activity SET occurred_at = now() - interval '200 days' WHERE id = $1`, activity)

	if e.waitingAt(e.as(), t, time.Now())[activity] {
		t.Fatal("200-day-old mail on an open deal is still daily work")
	}
}

// The reminder the pass filed retires with its request; one a human worked stays.
func TestAnAgedSystemReminderRetiresAndAWorkedOneStays(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	untouched := seedEmailRequest(t, e, "Please send slots", "meeting", OwedVerdictAsksUs)
	worked := seedEmailRequest(t, e, "Please send the offer", "commitment", OwedVerdictAsksUs)
	if err := store.CaptureEmailRequests(asClassifier(e), requestInstant.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	reminderOf := func(source ids.UUID) (ids.UUID, bool) {
		var id ids.UUID
		var archived bool
		if err := e.owner.QueryRow(context.Background(),
			`SELECT id, archived_at IS NOT NULL FROM activity WHERE source_activity_id = $1`, source).Scan(&id, &archived); err != nil {
			t.Fatalf("reading the reminder of %s: %v", source, err)
		}
		return id, archived
	}
	workedReminder, _ := reminderOf(worked)
	renamed := "Send the offer by Friday"
	if _, err := store.UpdateActivity(e.asSeat(e.rep), ids.From[ids.ActivityKind](workedReminder),
		UpdateActivityInput{Subject: &renamed}); err != nil {
		t.Fatalf("a human renaming the reminder: %v", err)
	}

	if err := store.CaptureEmailRequests(asClassifier(e), pastTheHorizon); err != nil {
		t.Fatal(err)
	}
	if _, archived := reminderOf(untouched); !archived {
		t.Fatal("the system's reminder outlived its request's horizon")
	}
	if _, archived := reminderOf(worked); archived {
		t.Fatal("a reminder a human worked was retired by age")
	}
	// Human-held work stays on its task, without duplicating the source for colleagues.
	colleague := e.asSeat(e.other)
	still := e.waitingAt(colleague, t, pastTheHorizon)
	if still[worked] {
		t.Error("a human-held reminder also appeared as a colleague's wait")
	}
	assertCurrentHeldRequest(t, e, workedReminder)
	if still[untouched] {
		t.Error("the request whose reminder nobody touched is still in the queue")
	}
	var done bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT is_done FROM activity WHERE source_activity_id = $1`, untouched).Scan(&done); err != nil {
		t.Fatal(err)
	}
	if done {
		t.Fatal("an aged reminder was completed, which would settle a request nobody answered")
	}
}

func assertCurrentHeldRequest(t *testing.T, e *loadEnv, task ids.UUID) {
	t.Helper()
	rows, _, err := storeKnowing(e).ListActivities(e.asSeat(e.rep), ListActivitiesInput{
		Kind: new("task"), AssigneeID: new(ids.From[ids.UserKind](e.rep)), AsOf: &pastTheHorizon,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if ids.UUID(row.Id) == task && row.AssigneeId != nil && ids.UUID(*row.AssigneeId) == e.rep {
			return
		}
	}
	t.Fatal("human-held task disappeared from its assignee's current tasks")
}

// A reminder its assignee pinned holds its request past the horizon. The aged
// pass leaves it open, and it stays the assignee's task, not a colleague's wait.
func TestAPinnedReminderHoldsItsRequestPastTheHorizon(t *testing.T) {
	t.Parallel()
	e := setupLoad(t)
	store := storeKnowing(e)
	id := seedEmailRequest(t, e, "Please send the pricing", "commitment", OwedVerdictAsksUs)
	if err := store.CaptureEmailRequests(asClassifier(e), requestInstant.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var reminder, assignee ids.UUID
	if err := e.owner.QueryRow(context.Background(),
		`SELECT id, assignee_id FROM activity WHERE source_activity_id = $1`, id).Scan(&reminder, &assignee); err != nil {
		t.Fatalf("reading the reminder the pass filed: %v", err)
	}
	if assignee != e.rep {
		t.Fatalf("the pass filed the reminder for %s, want the addressed rep", assignee)
	}
	if err := store.PinWorklistRow(e.asSeat(assignee), WorklistRowRef{Source: "task", RowID: reminder.String()}); err != nil {
		t.Fatalf("pinning the reminder: %v", err)
	}

	if err := store.CaptureEmailRequests(asClassifier(e), pastTheHorizon); err != nil {
		t.Fatal(err)
	}
	var archived bool
	if err := e.owner.QueryRow(context.Background(),
		`SELECT archived_at IS NOT NULL FROM activity WHERE id = $1`, reminder).Scan(&archived); err != nil {
		t.Fatal(err)
	}
	if archived {
		t.Fatal("the aged pass retired a reminder its assignee pinned")
	}
	if e.waitingAt(e.asSeat(e.other), t, pastTheHorizon)[id] {
		t.Error("a pinned request also appeared as a colleague's wait")
	}
	assertCurrentHeldRequest(t, e, reminder)
}

func TestClosedDealsRetireOnlyUntouchedReplyWork(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"won", "lost"} {
		e := setupLoad(t)
		pipeline, stage, deal := ids.NewV7(), ids.NewV7(), ids.NewV7()
		e.exec(t, `INSERT INTO pipeline (id, name) VALUES ($1, $2)`, pipeline, "Pipeline "+pipeline.String())
		e.exec(t, `INSERT INTO stage (id, pipeline_id, name, "position") VALUES ($1, $2, 'Qualified', 1)`, stage, pipeline)
		e.exec(t, `INSERT INTO deal (id, name, status, owner_id, pipeline_id, stage_id, source, captured_by)
		VALUES ($1, 'Aged renewal', 'open', $2, $3, $4, 'manual', 'system')`, deal, e.rep, pipeline, stage)
		store := storeKnowing(e)
		untouched := seedEmailRequest(t, e, "Please send slots", "meeting", OwedVerdictAsksUs)
		worked := seedEmailRequest(t, e, "Please send the offer", "commitment", OwedVerdictAsksUs)
		if err := store.CaptureEmailRequests(asClassifier(e), requestInstant.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		reminderOf := func(source ids.UUID) (ids.UUID, bool) {
			var id ids.UUID
			var done bool
			if err := e.owner.QueryRow(context.Background(),
				`SELECT id, is_done FROM activity WHERE source_activity_id = $1`, source).Scan(&id, &done); err != nil {
				t.Fatalf("reading the reminder of %s: %v", source, err)
			}
			return id, done
		}
		workedReminder, _ := reminderOf(worked)
		renamed := "Send the offer by Friday"
		if _, err := store.UpdateActivity(e.asSeat(e.rep), ids.From[ids.ActivityKind](workedReminder),
			UpdateActivityInput{Subject: &renamed}); err != nil {
			t.Fatalf("a human renaming the reminder: %v", err)
		}

		for _, source := range []ids.UUID{untouched, worked} {
			id, _ := reminderOf(source)
			e.exec(t, `INSERT INTO activity_link(id,activity_id,entity_type,deal_id) VALUES ($1,$2,'deal',$3)`, ids.NewV7(), id, deal)
		}
		ctx := e.asSeat(e.other)
		closer, ok := principal.Actor(ctx)
		if !ok {
			t.Fatal("missing closing seat")
		}
		delete(closer.Permissions.Objects, "activity")
		ctx = principal.WithActor(ctx, closer)
		retire := func() {
			t.Helper()
			if err := store.tx(ctx, func(tx pgx.Tx) error {
				return ReconcileDealRequestsTx(ctx, tx, ids.From[ids.DealKind](deal), false, requestInstant.Add(2*time.Hour))
			}); err != nil {
				t.Fatal(err)
			}
		}
		retire()
		if _, gone := reminderOf(untouched); gone {
			t.Fatal("open deal lost its reminder")
		}
		e.exec(t, `UPDATE deal SET status=$2,closed_at=now(),lost_reason=CASE WHEN $2='lost' THEN 'Lost bid' END WHERE id=$1`, deal, status)
		retire()
		retire()
		if _, gone := reminderOf(untouched); !gone {
			t.Fatalf("%s deal kept an untouched reminder", status)
		}
		closedID, _ := reminderOf(untouched)
		var automatic bool
		if err := e.owner.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM audit_log WHERE entity_type='activity' AND entity_id=$1 AND actor_type='system' AND actor_id=$2 AND on_behalf_of=$3 AND after->>'is_done'='true')`, closedID, dealRequestActor, e.other).Scan(&automatic); err != nil || !automatic {
			t.Fatalf("missing system close for seller: %v", err)
		}
		if _, gone := reminderOf(worked); gone {
			t.Fatal("edited reminder retired")
		}
		e.exec(t, `UPDATE deal SET status='open',closed_at=NULL,lost_reason=NULL WHERE id=$1`, deal)
		if err := store.tx(ctx, func(tx pgx.Tx) error {
			return ReconcileDealRequestsTx(ctx, tx, ids.From[ids.DealKind](deal), true, requestInstant.Add(3*time.Hour))
		}); err != nil {
			t.Fatal(err)
		}
		if _, done := reminderOf(untouched); done {
			t.Fatal("undo left an automatically closed reminder hidden")
		}
	}
}
