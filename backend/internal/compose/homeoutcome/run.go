// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// One recorded call outcome, step by step. The server first finds the row and
// the task it acts on. The plan says what the task, the call and the item
// change. The writes then run in that order, and the call is logged last, so
// the receipt it keeps holds what the other writes left.

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/calloutcome"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// outcomeRun is one outcome in flight.
type outcomeRun struct {
	o     Service
	in    callOutcomeInput
	user  ids.UUID
	now   time.Time
	hours calloutcome.Hours

	deal *commonapi.Deal
	lead *commonapi.Lead
	// task is the row's current open task, nil when the row has none.
	task *commonapi.Activity
	// taskContact is the contact the task named before the outcome.
	taskContact *ids.UUID

	plan    callPlan
	next    calloutcome.Next
	receipt storedReceipt
	result  briefapi.CallOutcomeResult
}

func (r *outcomeRun) record(ctx context.Context) (briefapi.CallOutcomeResult, error) {
	r.receipt = storedReceipt{Actor: r.user.String(), Item: r.in.item, Outcome: briefapi.CallOutcomeReceiptOutcome(r.in.outcome)}
	if err := r.loadItem(ctx); err != nil {
		return r.result, err
	}
	if err := r.admit(ctx); err != nil {
		return r.result, err
	}
	var err error
	if r.hours, err = r.o.workingHoursOf(ctx, r.user); err != nil {
		return r.result, err
	}
	r.result.Item = r.in.item
	if err := r.makePlan(ctx); err != nil {
		return r.result, err
	}
	if r.result.Status == briefapi.CallOutcomeResultStatusConfirmationNeeded {
		return r.finish(ctx)
	}
	if err := r.writeTask(ctx); err != nil {
		return r.result, err
	}
	if err := r.changeAndLog(ctx); err != nil {
		return r.result, err
	}
	r.result.Status = briefapi.CallOutcomeResultStatusRecorded
	return r.finish(ctx)
}

// changeAndLog changes the item and logs the call, which keeps the receipt. A
// deal is changed first, because the receipt names the stage move that closed
// it. A lead that is closed can no longer take a call. So its call is logged
// first, with the version the close is about to leave. The close then checks
// that it left that version.
func (r *outcomeRun) changeAndLog(ctx context.Context) error {
	if r.lead == nil || !r.plan.closeItem {
		if err := r.changeItem(ctx); err != nil {
			return err
		}
		if err := r.meetReplyDeadline(ctx); err != nil {
			return err
		}
		if err := r.logCall(ctx); err != nil {
			return err
		}
		return r.openDeal(ctx)
	}
	r.receipt.LeadVersionAfter = leadVersion(*r.lead) + leadCloseVersionSteps
	// Closing a lead stamps its first reply when it has none.
	r.receipt.StampedFirstResponse = r.lead.FirstResponseAt == nil
	if err := r.logCall(ctx); err != nil {
		return err
	}
	return r.changeItem(ctx)
}

// meetReplyDeadline stamps the lead's first reply when the call answered it.
// The next row Home draws is then right, and no event has to catch up. The
// first-response subscriber writes the same stamp and finds it set.
func (r *outcomeRun) meetReplyDeadline(ctx context.Context) error {
	if r.lead == nil || !contacts.CallMeetsFirstReply(r.plan.callOutcome) {
		return nil
	}
	set, err := r.o.contacts.RecordLeadFirstResponse(ctx, ids.From[ids.LeadKind](ids.UUID(r.lead.Id)), r.now)
	r.receipt.StampedFirstResponse = set
	return err
}

func (r *outcomeRun) loadItem(ctx context.Context) error {
	id := ids.UUID(r.in.item.Id)
	if r.in.item.Kind == briefapi.CallOutcomeItemKindDeal {
		deal, err := r.o.deals.GetDeal(ctx, ids.From[ids.DealKind](id), storekit.LiveOnly)
		if err != nil {
			return r.o.archivedOrNot(ctx, "deal", id, err)
		}
		if deal.Status != commonapi.DealStatusOpen {
			return httperr.Validation("item.id", "item_closed", "this deal is closed")
		}
		r.deal = &deal
		return nil
	}
	lead, err := r.o.contacts.GetLead(ctx, ids.From[ids.LeadKind](id), storekit.LiveOnly)
	if err != nil {
		return r.o.archivedOrNot(ctx, "lead", id, err)
	}
	r.lead = &lead
	return nil
}

// itemOwner is who answers for the row: the deal's owner or the lead's.
func (r *outcomeRun) itemOwner() *ids.UUID {
	var owner *openapi_types.UUID
	if r.deal != nil {
		owner = r.deal.OwnerId
	} else if r.lead != nil {
		owner = r.lead.OwnerId
	}
	if owner == nil {
		return nil
	}
	return new(ids.UUID(*owner))
}

// itemCompany is the company the deal or lead belongs to.
func (r *outcomeRun) itemCompany() *ids.UUID {
	if r.deal != nil && r.deal.CompanyId != nil {
		return new(ids.UUID(*r.deal.CompanyId))
	}
	if r.lead != nil && r.lead.CompanyId != nil {
		return new(ids.UUID(*r.lead.CompanyId))
	}
	return nil
}

// admit finds the task the outcome acts on and checks who may record on the
// row. The task is the task Home's row cites, read in this transaction. A task
// the screen names must be that task. With no task named, that task is used.
func (r *outcomeRun) admit(ctx context.Context) error {
	kind, item := string(r.in.item.Kind), ids.UUID(r.in.item.Id)
	open, _, err := r.o.activities.ListOpenTasks(ctx, activities.ListOpenTasksInput{EntityType: &kind, EntityID: &item, Limit: openTaskLookAhead})
	if err != nil {
		return err
	}
	isOwner := r.isItemOwner()
	if !isOwner && !assignedTo(open, r.user) {
		return apperrors.ErrPermissionDenied
	}
	current, found, err := r.currentTask(ctx, open)
	if err != nil {
		return err
	}
	if found {
		if err := r.loadTask(ctx, current, isOwner); err != nil {
			return err
		}
	}
	if err := r.checkNamedTask(ctx, current, found, len(open), probeRights(isOwner || r.task != nil)); err != nil {
		return err
	}
	return r.admitContact(ctx)
}

func (r *outcomeRun) isItemOwner() bool {
	owner := r.itemOwner()
	return owner != nil && *owner == r.user
}

// probeRights says whether the caller may learn that a named task is archived.
// Only the row's owner or the assignee of its current task may.
type probeRights bool

// checkNamedTask refuses a named task that is not the current one. It also asks
// for a name when open tasks exist but none is current.
func (r *outcomeRun) checkNamedTask(ctx context.Context, current ids.UUID, found bool, openCount int, mayProbe probeRights) error {
	switch {
	case r.in.taskID != nil && (!found || current != *r.in.taskID):
		if mayProbe {
			if err := r.o.archivedNamed(ctx, "activity", *r.in.taskID, func(tx pgx.Tx) (bool, error) {
				return linkedToItem(ctx, tx, *r.in.taskID, r.in.item)
			}); err != nil {
				return err
			}
		}
		return httperr.Validation("task_id", "not_current_task", "this is not the task Home shows for this row")
	case r.in.taskID == nil && !found && openCount > 0:
		return httperr.Validation("task_id", "task_required", "choose the task this call answers")
	}
	return nil
}

// loadTask reads the current task and checks that the user may record on it.
func (r *outcomeRun) loadTask(ctx context.Context, current ids.UUID, isOwner bool) error {
	task, err := r.o.activities.GetActivity(ctx, ids.From[ids.ActivityKind](current), storekit.LiveOnly)
	if err != nil {
		return err
	}
	if !isOwner && (task.AssigneeId == nil || ids.UUID(*task.AssigneeId) != r.user) {
		return apperrors.ErrPermissionDenied
	}
	r.task = &task
	r.taskContact = firstLinked(task, string(commonapi.ActivityLinkEntityTypeContact))
	return nil
}

// openTaskLookAhead is how many open tasks of the row the admission reads.
const openTaskLookAhead = 25

func assignedTo(tasks []activities.OpenTask, user ids.UUID) bool {
	for _, task := range tasks {
		if task.AssigneeID != nil && *task.AssigneeID == user {
			return true
		}
	}
	return false
}

// currentTask is the open task of the row that Home cites. A deal reads it from
// its stored standing, which it first brings up to date when that standing does
// not agree with the open tasks. A lead has no standing, so its soonest open
// task is its current one.
func (r *outcomeRun) currentTask(ctx context.Context, open []activities.OpenTask) (ids.UUID, bool, error) {
	if r.deal == nil {
		if len(open) == 0 {
			return ids.UUID{}, false, nil
		}
		return open[0].ID, true, nil
	}
	deal := ids.UUID(r.deal.Id)
	current, found, err := r.o.currentTask(ctx, r.user, deal)
	if err != nil {
		return ids.UUID{}, false, err
	}
	if found && agreesWith(current, open, r.in.taskID) {
		return current, true, nil
	}
	if err := r.o.restand(ctx, deal); err != nil {
		return ids.UUID{}, false, err
	}
	current, found, err = r.o.currentTask(ctx, r.user, deal)
	if err != nil || !found || !isOpen(current, open) {
		return ids.UUID{}, false, err
	}
	return current, true, nil
}

// agreesWith says whether the stored standing's task can be trusted as it stands.
func agreesWith(current ids.UUID, open []activities.OpenTask, named *ids.UUID) bool {
	if !isOpen(current, open) {
		return false
	}
	return named == nil || *named == current
}

func isOpen(task ids.UUID, open []activities.OpenTask) bool {
	for _, o := range open {
		if o.ID == task {
			return true
		}
	}
	return false
}

// admitContact refuses a contact that does not work at the company of the row.
func (r *outcomeRun) admitContact(ctx context.Context) error {
	if r.in.contactID == nil {
		return nil
	}
	company := r.itemCompany()
	employers, err := r.o.contacts.CurrentEmployers(ctx, []ids.UUID{*r.in.contactID})
	if err != nil {
		return err
	}
	employer, works := employers[*r.in.contactID]
	if company == nil || !works || ids.UUID(employer.CompanyId) != *company {
		if err := r.o.archivedContact(ctx, *r.in.contactID); err != nil {
			return err
		}
		return httperr.Validation("contact_id", "contact_not_of_company", "choose a contact of this company")
	}
	return nil
}

func firstLinked(a commonapi.Activity, entityType string) *ids.UUID {
	if a.Links == nil {
		return nil
	}
	for _, link := range *a.Links {
		if string(link.EntityType) == entityType {
			return new(ids.UUID(link.EntityId))
		}
	}
	return nil
}
