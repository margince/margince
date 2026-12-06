// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

// A deal's open system tasks follow it to its next owner. Each task comes from
// the writer that files it in production: the nightly check, the overnight
// follow-up or the decision seam. Each owner change goes through the deal store
// every handler is built with.

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func (e *assuranceJobEnv) handDealTo(t *testing.T, deal, to ids.UUID, inst deals.Installation) {
	t.Helper()
	store := deals.NewStore(e.DB(), inst)
	if _, err := store.UpdateDeal(e.Admin(), ids.From[ids.DealKind](deal),
		deals.UpdateDealInput{OwnerID: new(ids.From[ids.UserKind](to))}); err != nil {
		t.Fatalf("handing the deal over: %v", err)
	}
}

func (e *assuranceJobEnv) assigneeOf(t *testing.T, task ids.UUID) *ids.UUID {
	t.Helper()
	var seat *ids.UUID
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT assignee_id FROM activity WHERE id = $1`, task).Scan(&seat); err != nil {
		t.Fatalf("reading the task's assignee: %v", err)
	}
	return seat
}

// nightlyTask runs the nightly check and answers its one task and the deal.
func (e *assuranceJobEnv) nightlyTask(t *testing.T) (task, deal ids.UUID) {
	t.Helper()
	if err := e.run(t); err != nil {
		t.Fatalf("the nightly check: %v", err)
	}
	tasks := e.bundledTasks(t)
	if len(tasks) != 1 || tasks[0].dealID == nil {
		t.Fatalf("the nightly check minted %+v, want one task linked to a deal", tasks)
	}
	if got := e.assigneeOf(t, tasks[0].id); got == nil || *got != e.Rep1 {
		t.Fatalf("the nightly task is held by %v, want its deal's owner %s", got, e.Rep1)
	}
	return tasks[0].id, *tasks[0].dealID
}

func wantHolder(t *testing.T, what string, got *ids.UUID, want ids.UUID) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s is held by %v, want %s", what, got, want)
	}
}

// The nightly check's task moves to the new owner with the deal and stays there
// after the next run. The move carries the owner change's correlation id.
func TestTheNightlyTaskFollowsItsDealToTheNewOwner(t *testing.T) {
	e := setupAssuranceJob(t)
	task, deal := e.nightlyTask(t)

	e.handDealTo(t, deal, e.Rep2, DealsInstallation())

	wantHolder(t, "the nightly task after the hand-over", e.assigneeOf(t, task), e.Rep2)
	shared := e.WsCount(t, `
		SELECT count(*) FROM event_outbox moved
		  JOIN event_outbox changed ON changed.envelope->'trace'->>'correlation_id' = moved.envelope->'trace'->>'correlation_id'
		 WHERE moved.envelope->>'type' = 'activity.updated' AND moved.envelope->'entity'->>'id' = $1
		   AND changed.envelope->>'type' = 'deal.owner_changed' AND changed.envelope->'entity'->>'id' = $2`,
		task.String(), deal.String())
	if shared != 1 {
		t.Errorf("%d task moves share the owner change's correlation id, want 1", shared)
	}
	if err := e.run(t); err != nil {
		t.Fatalf("the check after the hand-over: %v", err)
	}
	wantHolder(t, "the nightly task after the next run", e.assigneeOf(t, task), e.Rep2)
}

// A task somebody gave to a colleague stays with that colleague.
func TestATaskGivenToAColleagueStaysWhenTheDealMoves(t *testing.T) {
	e := setupAssuranceJob(t)
	task, deal := e.nightlyTask(t)
	if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](task),
		activities.UpdateActivityInput{AssigneeID: new(ids.From[ids.UserKind](e.Rep3))}); err != nil {
		t.Fatalf("giving the task to a colleague: %v", err)
	}

	e.handDealTo(t, deal, e.Rep2, DealsInstallation())

	wantHolder(t, "the task given to a colleague", e.assigneeOf(t, task), e.Rep3)
}

// A finished or archived task is history, and keeps its holder.
func TestAFinishedOrArchivedTaskStaysWhenTheDealMoves(t *testing.T) {
	for name, retire := range map[string]func(*testing.T, *assuranceJobEnv, ids.UUID){
		"done": func(t *testing.T, e *assuranceJobEnv, task ids.UUID) {
			done := true
			if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](task),
				activities.UpdateActivityInput{IsDone: &done}); err != nil {
				t.Fatalf("finishing the task: %v", err)
			}
		},
		"archived": func(t *testing.T, e *assuranceJobEnv, task ids.UUID) {
			if _, err := e.Activities.ArchiveActivity(e.Admin(), ids.From[ids.ActivityKind](task), nil); err != nil {
				t.Fatalf("archiving the task: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := setupAssuranceJob(t)
			task, deal := e.nightlyTask(t)
			retire(t, e, task)

			e.handDealTo(t, deal, e.Rep2, DealsInstallation())

			wantHolder(t, "the "+name+" task", e.assigneeOf(t, task), e.Rep1)
		})
	}
}

// A new owner who cannot hold work leaves the task with the previous owner,
// and the owner change itself goes through.
func TestAnOwnerWhoCannotHoldWorkLeavesTheTaskWhereItIs(t *testing.T) {
	e := setupAssuranceJob(t)
	task, deal := e.nightlyTask(t)
	e.WsExec(t, `UPDATE app_user SET status = 'invited' WHERE id = $1`, e.Rep3)

	err := e.DB().Tx(e.Admin(), func(tx pgx.Tx) error {
		moved, err := activities.FollowDealSystemTasksTx(e.Admin(), tx, deal, &e.Rep1, &e.Rep3)
		if moved != 0 {
			t.Errorf("%d tasks moved to a seat that cannot hold work, want none", moved)
		}
		return err
	})
	if err != nil {
		t.Fatalf("the hand-over to a seat that cannot hold work: %v", err)
	}
	wantHolder(t, "the task", e.assigneeOf(t, task), e.Rep1)
}

// A task whose owner change moved nothing is handed on by the next run.
func TestTheNextRunHandsOnATaskTheOwnerChangeDidNotMove(t *testing.T) {
	e := setupAssuranceJob(t)
	task, deal := e.nightlyTask(t)
	noFollow := DealsInstallation()
	noFollow.FollowOwner = func(context.Context, pgx.Tx, ids.UUID, *ids.UUID, *ids.UUID) error { return nil }
	e.handDealTo(t, deal, e.Rep2, noFollow)
	wantHolder(t, "the task before the next run", e.assigneeOf(t, task), e.Rep1)

	if err := e.run(t); err != nil {
		t.Fatalf("the check after the hand-over: %v", err)
	}

	wantHolder(t, "the task after the next run", e.assigneeOf(t, task), e.Rep2)
}

// The overnight follow-up moves with the deal. A decision a manager recorded
// names its own assignee, so it stays.
func TestTheOvernightFollowUpMovesAndADecisionStays(t *testing.T) {
	e := setupReconcile(t)
	deal := e.SeedDeal(t, "Handed over", e.pipeline, e.open, &e.Rep1)
	e.seedInteraction(t, deal, "call", "Discovery call", 1)
	if err := e.reconcile(); err != nil {
		t.Fatal(err)
	}
	seam := newSalesDecisions(InstallationDB(e.Pool))
	_, _, err := seam.Record(e.Admin(), crmcontracts.SalesDecisionInput{
		Decision: "Call the buyer about the budget",
		DealId:   openapi_types.UUID(deal),
		OwnerId:  openapi_types.UUID(e.Rep1),
		ReviewOn: openapi_types.Date{Time: time.Now().AddDate(0, 0, 7)},
	})
	if err != nil {
		t.Fatalf("recording the decision: %v", err)
	}

	e.reassignAsTheProduct(t, deal, &e.Rep2)

	held := func(where string) *ids.UUID {
		var seat *ids.UUID
		if err := e.owner.QueryRow(context.Background(), `
			SELECT a.assignee_id FROM activity a JOIN activity_link l ON l.activity_id = a.id
			 WHERE l.deal_id = $1 AND `+where, deal).Scan(&seat); err != nil {
			t.Fatalf("reading who holds %s: %v", where, err)
		}
		return seat
	}
	wantHolder(t, "the overnight follow-up", held(`a.source_system = 'overnight-reconcile'`), e.Rep2)
	wantHolder(t, "the decision", held(`a.source_system = 'analytics_decision'`), e.Rep1)
}

// The data task hands on a task that an earlier owner change left with the
// previous owner. It leaves a task given to a colleague alone.
func TestTheDataTaskHandsStrandedTasksToTheDealsOwner(t *testing.T) {
	e := setupAssuranceJob(t)
	task, deal := e.nightlyTask(t)
	noFollow := DealsInstallation()
	noFollow.FollowOwner = func(context.Context, pgx.Tx, ids.UUID, *ids.UUID, *ids.UUID) error { return nil }
	e.handDealTo(t, deal, e.Rep2, noFollow)
	given := ids.From[ids.UserKind](e.Rep3)
	var estimated int64
	ctx := principal.SystemActing(e.Admin(), "system:datatask-test")
	step := activities.DealOwnerSystemTasksDataTask().Steps[0]
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		var err error
		estimated, _, err = step.Estimate(ctx, tx, 1000)
		return err
	}); err != nil || estimated != 1 {
		t.Fatalf("estimate = %d, %v, want the one deal", estimated, err)
	}

	runMachineAddressTask(ctx, t, e.Env, activities.DealOwnerSystemTasksDataTask())

	wantHolder(t, "the stranded task", e.assigneeOf(t, task), e.Rep2)
	if _, err := e.Activities.UpdateActivity(e.Admin(), ids.From[ids.ActivityKind](task),
		activities.UpdateActivityInput{AssigneeID: &given}); err != nil {
		t.Fatalf("giving the task to a colleague: %v", err)
	}
	runMachineAddressTask(ctx, t, e.Env, activities.DealOwnerSystemTasksDataTask())
	wantHolder(t, "the task given to a colleague after a second run", e.assigneeOf(t, task), e.Rep3)
}
