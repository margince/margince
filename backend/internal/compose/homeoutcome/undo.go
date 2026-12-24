// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homeoutcome

// Taking a call outcome back. The receipt is read from the call the outcome
// logged. Each inverse runs only while the thing is as the outcome left it.
// So a colleague's newer change, or a later outcome, stays. The call is
// archived first, which uses the receipt up. The same call answers
// nothing_to_undo the second time, under any idempotency key.

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// undoRun is one outcome being taken back.
type undoRun struct {
	o       Service
	receipt storedReceipt
	user    ids.UUID
}

// Undo removes the logged call and puts back what the outcome changed. Only the
// seller who recorded the outcome can do it, and a call that is no outcome's, or
// that another seller recorded, answers not found.
func (o Service) Undo(ctx context.Context, callID openapi_types.UUID) (briefapi.CallOutcomeResult, error) {
	var out briefapi.CallOutcomeResult
	if err := httperr.RequireBodyID("call_id", ids.UUID(callID)); err != nil {
		return out, err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return out, auth.RequireMember(ctx)
	}
	err := database.WithWriteTx(ctx, o.pool, func(ctx context.Context) error {
		ctx = o.withOncePerWrite(ctx)
		call, err := o.activities.GetActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(callID)), storekit.IncludeArchived)
		if err != nil {
			return err
		}
		receipt, ok := receiptOf(call)
		if !ok || receipt.Actor != actor.UserID.String() {
			return apperrors.ErrNotFound
		}
		if receipt.OpensDeal {
			out, err = o.opensDealAnswer(ctx, actor.UserID, receipt)
			return err
		}
		if err := o.callMatchesReceipt(ctx, call, receipt); err != nil {
			return err
		}
		run := undoRun{o: o, receipt: receipt, user: actor.UserID}
		out, err = run.undo(ctx, call)
		return err
	})
	return out, err
}

// opensDealAnswer is the answer to the undo of an outcome that opened a deal.
// The contact and the deal stay, so nothing is taken back and nothing is written.
func (o Service) opensDealAnswer(ctx context.Context, user ids.UUID, receipt storedReceipt) (briefapi.CallOutcomeResult, error) {
	res := briefapi.CallOutcomeResult{Item: receipt.Item, Status: briefapi.CallOutcomeResultStatusNothingToUndo}
	return res, o.readItem(ctx, user, &res, false)
}

// callMatchesReceipt checks the call against what its receipt claims. The call
// was recorded by the receipt's seller, is filed on the receipt's item and has
// the receipt's task as its source. A call that fails any of these answers not
// found. So a receipt cannot point at records the call has no part in.
func (o Service) callMatchesReceipt(ctx context.Context, call commonapi.Activity, receipt storedReceipt) error {
	if call.Kind != commonapi.ActivityKindCall || call.CapturedBy == nil || *call.CapturedBy != "human:"+receipt.Actor ||
		!linksTo(call, string(receipt.Item.Kind), ids.UUID(receipt.Item.Id)) {
		return apperrors.ErrNotFound
	}
	source, err := o.activities.SourceActivityOf(ctx, ids.From[ids.ActivityKind](ids.UUID(call.Id)))
	if err != nil {
		return err
	}
	if (source == nil) != (receipt.TaskID == nil) || (source != nil && source.String() != *receipt.TaskID) {
		return apperrors.ErrNotFound
	}
	return nil
}

func linksTo(a commonapi.Activity, entityType string, id ids.UUID) bool {
	if a.Links == nil {
		return false
	}
	for _, link := range *a.Links {
		if string(link.EntityType) == entityType && ids.UUID(link.EntityId) == id {
			return true
		}
	}
	return false
}

func (u *undoRun) undo(ctx context.Context, call commonapi.Activity) (briefapi.CallOutcomeResult, error) {
	res := briefapi.CallOutcomeResult{Item: u.receipt.Item, Status: briefapi.CallOutcomeResultStatusNothingToUndo}
	if call.ArchivedAt != nil {
		return res, u.readBack(ctx, &res, false)
	}
	res.Status = briefapi.CallOutcomeResultStatusUndone
	if _, err := u.o.activities.ArchiveActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(call.Id)), nil); err != nil {
		return res, err
	}
	if err := u.reopenItem(ctx); err != nil {
		return res, err
	}
	if err := u.releaseFirstResponse(ctx); err != nil {
		return res, err
	}
	if err := u.restoreContact(ctx); err != nil {
		return res, err
	}
	if err := u.restoreTask(ctx); err != nil {
		return res, err
	}
	return res, u.readBack(ctx, &res, true)
}

// releaseFirstResponse takes back the first reply the outcome stamped, unless a
// remaining touch answers the lead. A lead that stayed closed is not touched.
func (u *undoRun) releaseFirstResponse(ctx context.Context) error {
	if !u.receipt.StampedFirstResponse || u.receipt.Item.Kind != briefapi.CallOutcomeItemKindLead {
		return nil
	}
	id := ids.From[ids.LeadKind](ids.UUID(u.receipt.Item.Id))
	lead, err := u.o.contacts.GetLead(ctx, id, storekit.IncludeArchived)
	if err != nil || lead.ArchivedAt != nil {
		return err
	}
	return u.o.contacts.ReleaseFirstResponse(ctx, id, u.o.now().UTC())
}

// readBack counts the attempts as they stand and reads the item's row.
func (u *undoRun) readBack(ctx context.Context, res *briefapi.CallOutcomeResult, changed bool) error {
	if u.receipt.TaskID != nil && !u.receipt.TaskCreated {
		task := ids.UUID(mustParse(*u.receipt.TaskID))
		count, err := u.o.countUnreached(ctx, &task)
		if err != nil {
			return err
		}
		res.Attempts = count
	}
	return u.o.readItem(ctx, u.user, res, changed)
}

// reopenItem opens a deal or lead the outcome closed, while nothing has moved it since.
func (u *undoRun) reopenItem(ctx context.Context) error {
	id := ids.UUID(u.receipt.Item.Id)
	if u.receipt.LeadVersionAfter != 0 {
		lead, err := u.o.contacts.GetLead(ctx, ids.From[ids.LeadKind](id), storekit.IncludeArchived)
		if err != nil || leadVersion(lead) != u.receipt.LeadVersionAfter || lead.Status != commonapi.LeadStatusDisqualified {
			return err
		}
		_, err = u.o.contacts.ReopenLead(ctx, ids.From[ids.LeadKind](id))
		return err
	}
	if u.receipt.CloseHistoryID == nil || u.receipt.StageBefore == nil {
		return nil
	}
	closed := deals.ConfirmedClose{
		StageBefore: ids.From[ids.StageKind](mustParse(*u.receipt.StageBefore)), HistoryID: mustParse(*u.receipt.CloseHistoryID),
	}
	if u.receipt.CloseAuditID != nil {
		closed.AuditLogID = mustParse(*u.receipt.CloseAuditID)
	}
	_, err := u.o.deals.ReopenConfirmedClose(ctx, ids.From[ids.DealKind](id), closed)
	return err
}

// liveTask reads the task the outcome acted on, and reports false when it is
// gone or no longer at the version the outcome left.
func (u *undoRun) liveTask(ctx context.Context) (commonapi.Activity, bool, error) {
	var none commonapi.Activity
	if u.receipt.TaskID == nil {
		return none, false, nil
	}
	task, err := u.o.activities.GetActivity(ctx, ids.From[ids.ActivityKind](mustParse(*u.receipt.TaskID)), storekit.LiveOnly)
	if errors.Is(err, apperrors.ErrNotFound) {
		return none, false, nil
	}
	if err != nil || versionOf(task) != u.receipt.TaskVersionAfter {
		return none, false, err
	}
	return task, true, nil
}

// restoreContact gives the task its former contact back, unless anything changed the task since.
func (u *undoRun) restoreContact(ctx context.Context) error {
	if u.receipt.ContactAfter == nil || u.receipt.ContactBefore == nil {
		return nil
	}
	task, ok, err := u.liveTask(ctx)
	if err != nil || !ok {
		return err
	}
	_, err = u.o.activities.RelinkActivity(ctx, ids.From[ids.ActivityKind](ids.UUID(task.Id)), activities.RelinkActivityInput{
		EntityType: string(commonapi.ActivityLinkEntityTypeContact), EntityID: mustParse(*u.receipt.ContactBefore),
		ReplaceExistingOfType: true, IfVersion: new(versionOf(task)),
	})
	return err
}

// restoreTask puts the task back as the outcome found it, or removes the task
// the outcome made. It does so only while the task is at the version the
// outcome left.
func (u *undoRun) restoreTask(ctx context.Context) error {
	if u.receipt.ContactAfter != nil {
		return nil
	}
	task, ok, err := u.liveTask(ctx)
	if err != nil || !ok {
		return err
	}
	id := ids.From[ids.ActivityKind](ids.UUID(task.Id))
	if u.receipt.TaskCreated {
		_, err = u.o.activities.ArchiveActivity(ctx, id, nil)
		return err
	}
	before := u.receipt.TaskBefore
	if before == nil {
		return nil
	}
	in := activities.UpdateActivityInput{Subject: &before.Subject, DueHasTime: &before.DueHasTime, IsDone: &before.IsDone, IfVersion: new(versionOf(task))}
	if before.DueAt != nil {
		in.DueAt = before.DueAt
	} else {
		in.Clear, in.DueHasTime = []string{"due_at"}, nil
	}
	_, err = u.o.activities.UpdateActivity(ctx, id, in)
	return err
}

// mustParse reads an id the receipt holds. receiptOf has already refused a receipt whose ids do not parse.
func mustParse(s string) ids.UUID {
	id, err := ids.Parse(s)
	if err != nil {
		return ids.Nil
	}
	return id
}
