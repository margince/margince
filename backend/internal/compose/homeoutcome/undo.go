// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// Taking a call outcome back. Each inverse runs only while nobody has changed
// the thing since, so a colleague's newer edit stands and the row is
// recomputed from the facts as they are now.

import (
	"context"
	"errors"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// undoRun is one outcome being taken back.
type undoRun struct {
	o       Service
	receipt crmcontracts.CallOutcomeReceipt
	user    ids.UUID
}

// Undo removes the logged call and puts back what the outcome changed.
func (o Service) Undo(ctx context.Context, receipt crmcontracts.CallOutcomeReceipt) (crmcontracts.CallOutcomeResult, error) {
	var out crmcontracts.CallOutcomeResult
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return out, auth.RequireMember(ctx)
	}
	err := database.WithWriteTx(ctx, o.pool, func(ctx context.Context) error {
		run := undoRun{o: o, receipt: receipt, user: actor.UserID}
		var err error
		out, err = run.undo(ctx)
		return err
	})
	return out, err
}

func (u *undoRun) undo(ctx context.Context) (crmcontracts.CallOutcomeResult, error) {
	res := crmcontracts.CallOutcomeResult{Item: u.receipt.Item, Status: crmcontracts.CallOutcomeResultStatusUndone}
	if _, err := u.o.activities.ArchiveActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(u.receipt.CallId)), nil); err != nil {
		return res, err
	}
	if err := u.reopenItem(ctx); err != nil {
		return res, err
	}
	if err := u.restoreContact(ctx); err != nil {
		return res, err
	}
	if err := u.restoreTask(ctx); err != nil {
		return res, err
	}
	taskID := u.receipt.TaskId
	if taskID != nil && u.receipt.CreatedTaskId == nil {
		count, err := u.o.countUnreached(ctx, new(ids.UUID(*taskID)))
		if err != nil {
			return res, err
		}
		res.Attempts = count
	}
	return res, u.o.readItem(ctx, u.user, &res, true)
}

// reopenItem opens a deal or lead the outcome closed, while it is still closed.
func (u *undoRun) reopenItem(ctx context.Context) error {
	if u.receipt.Closed == nil || !*u.receipt.Closed {
		return nil
	}
	id := ids.UUID(u.receipt.Item.Id)
	if u.receipt.Item.Kind == crmcontracts.CallOutcomeItemKindLead {
		lead, err := u.o.contacts.GetLead(ctx, ids.From[ids.LeadKind](id), storekit.IncludeArchived)
		if err != nil || lead.Status != crmcontracts.LeadStatusDisqualified {
			return err
		}
		_, err = u.o.contacts.ReopenLead(ctx, ids.From[ids.LeadKind](id))
		return err
	}
	dealID := ids.From[ids.DealKind](id)
	deal, err := u.o.deals.GetDeal(ctx, dealID, storekit.IncludeArchived)
	if err != nil || deal.Status != crmcontracts.DealStatusLost || u.receipt.StageBeforeId == nil {
		return err
	}
	_, err = u.o.deals.AdvanceDeal(ctx, dealID, deals.AdvanceDealInput{ToStageID: ids.From[ids.StageKind](ids.UUID(*u.receipt.StageBeforeId))})
	return err
}

// restoreContact gives the task its former contact back, unless somebody chose another since.
func (u *undoRun) restoreContact(ctx context.Context) error {
	if u.receipt.TaskId == nil || u.receipt.ContactAfterId == nil || u.receipt.ContactBeforeId == nil {
		return nil
	}
	task, ok, err := u.liveTask(ctx, ids.UUID(*u.receipt.TaskId))
	if err != nil || !ok {
		return err
	}
	current := firstLinked(task, string(crmcontracts.ActivityLinkEntityTypeContact))
	if current == nil || *current != ids.UUID(*u.receipt.ContactAfterId) {
		return nil
	}
	_, err = u.o.activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(task.Id)), activities.RelinkActivityInput{
		EntityType: string(crmcontracts.ActivityLinkEntityTypeContact), EntityID: ids.UUID(*u.receipt.ContactBeforeId), ReplaceExistingOfType: true,
	})
	return err
}

// restoreTask puts the task back as the outcome found it. A task the outcome
// made is removed. A task somebody changed after the outcome keeps their change.
func (u *undoRun) restoreTask(ctx context.Context) error {
	if u.receipt.TaskId == nil {
		return nil
	}
	task, ok, err := u.liveTask(ctx, ids.UUID(*u.receipt.TaskId))
	if err != nil || !ok {
		return err
	}
	if u.receipt.CreatedTaskId != nil {
		return u.removeMadeTask(ctx, task)
	}
	if u.receipt.TaskBefore == nil || u.receipt.TaskAfter == nil || !sameTaskState(*taskStateOf(task), *u.receipt.TaskAfter) {
		return nil
	}
	before := *u.receipt.TaskBefore
	in := activities.UpdateActivityInput{Subject: &before.Subject, DueHasTime: &before.DueHasTime, IsDone: &before.IsDone}
	if before.DueAt != nil {
		in.DueAt = before.DueAt
	} else {
		in.Clear, in.DueHasTime = []string{"due_at"}, nil
	}
	if task.Version != nil {
		in.IfVersion = new(int64(*task.Version))
	}
	_, err = u.o.activities.UpdateActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(task.Id)), in)
	return err
}

// removeMadeTask archives the task the outcome made, while it is still as made.
func (u *undoRun) removeMadeTask(ctx context.Context, task crmcontracts.Activity) error {
	if u.receipt.TaskAfter == nil || !sameTaskState(*taskStateOf(task), *u.receipt.TaskAfter) {
		return nil
	}
	_, err := u.o.activities.ArchiveActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(task.Id)), nil)
	return err
}

// liveTask reads the task, and reports false when it is gone.
func (u *undoRun) liveTask(ctx context.Context, id ids.UUID) (crmcontracts.Activity, bool, error) {
	task, err := u.o.activities.GetActivity(ctx, ids.From[ids.ActivityKind](id), storekit.LiveOnly)
	if err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return task, false, nil
		}
		return task, false, err
	}
	return task, true, nil
}

func sameTaskState(a, b crmcontracts.CallOutcomeTaskState) bool {
	if a.Subject != b.Subject || a.DueHasTime != b.DueHasTime || a.IsDone != b.IsDone {
		return false
	}
	if a.DueAt == nil || b.DueAt == nil {
		return a.DueAt == nil && b.DueAt == nil
	}
	return a.DueAt.Truncate(time.Second).Equal(b.DueAt.Truncate(time.Second))
}
