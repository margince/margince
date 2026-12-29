// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Undoing a bulk change: a compensating bulk change of its own, run through
// the same engine, previewed and confirmed the same way.
//
// The undo's items are the records the change altered, each pinned to the
// version the change left it at. A record that has moved since is skipped as
// changed_since_batch rather than overwritten; a reassignment goes back to the
// owner it had; an archive is un-archived by its owning module, which also
// refuses a record merged, erased or whose email or domain another live record
// holds now. The undo gets its own batch id and bulk_operation row, linked to
// the change it reversed, and a change is undone once.

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	bulkapi "github.com/margince/margince/backend/internal/contracts/bulk"
	"github.com/margince/margince/backend/internal/modules/collections"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// bulkUndoPlan is what an undo puts back.
type bulkUndoPlan struct {
	// batchID is the change being undone.
	batchID ids.UUID
	// ownersBefore is each record's owner before the change.
	ownersBefore map[openapi_types.UUID]*openapi_types.UUID
	// tasks is the task create_task filed under each record.
	tasks map[openapi_types.UUID]bulkCreatedTask
	// taggings is the tag assignment add_tag made on each record.
	taggings map[openapi_types.UUID]openapi_types.UUID
	// removals is the audit row remove_tag or remove_from_list wrote per record.
	removals map[openapi_types.UUID]openapi_types.UUID
	// stageMoves is the stage move_stage took each deal from and the history
	// row it wrote, which the undo puts back and marks as reversed.
	stageMoves map[openapi_types.UUID]bulkStageBefore
}

// removalOf answers the removal an undo restores a record's link from. A
// batch recorded before removals were kept names none, and nothing is kept
// to put back.
func (p *bulkUndoPlan) removalOf(id openapi_types.UUID) (ids.UUID, error) {
	removal, known := p.removals[id]
	if !known {
		return ids.Nil, collections.ErrRemovalUnkept
	}
	return ids.UUID(removal), nil
}

// bulkCreatedTask is one task create_task filed, at the version it left it.
type bulkCreatedTask struct {
	id      openapi_types.UUID
	version int64
}

var (
	errBulkAlreadyUndone = &httperr.DetailedError{
		Status: http.StatusConflict, Code: "bulk_already_undone",
		Detail: "this bulk change was already undone; a change is undone once",
	}
	errBulkUndoOfUndo = &httperr.DetailedError{
		Status: http.StatusConflict, Code: "bulk_undo_not_undoable",
		Detail: "this is an undo; it is not undone in turn. Make the change again instead",
	}
	errBulkNothingToUndo = &httperr.DetailedError{
		Status: http.StatusConflict, Code: "bulk_nothing_to_undo",
		Detail: "this bulk change changed no record the undo can name, so there is nothing to put back",
	}
)

// PreviewUndo answers what undoing the change batchID would do.
func (e *bulkEngine) PreviewUndo(ctx context.Context, batchID ids.UUID) (bulkapi.BulkChangePreview, error) {
	change, err := e.undoChange(ctx, batchID)
	if err != nil {
		return bulkapi.BulkChangePreview{}, err
	}
	return e.Preview(ctx, change)
}

// Undo puts back what the change batchID did, under confirmToken when the
// change altered more than bulkConfirmAbove records.
func (e *bulkEngine) Undo(ctx context.Context, batchID ids.UUID, confirmToken string) (bulkapi.BulkChangeResult, error) {
	change, err := e.undoChange(ctx, batchID)
	if err != nil {
		return bulkapi.BulkChangeResult{}, err
	}
	change.confirmToken = confirmToken
	return e.Execute(ctx, change)
}

// undoChange reads the change batchID and answers the change that reverses it.
// The once-only rule is asked here for a fast answer and again when the undo
// records itself, under the unique index, where two racing undos meet.
func (e *bulkEngine) undoChange(ctx context.Context, batchID ids.UUID) (bulkChange, error) {
	var op bulkOperation
	err := e.db.Tx(ctx, func(tx pgx.Tx) error {
		var err error
		op, err = readBulkOperation(ctx, tx, batchID)
		return err
	})
	switch {
	case err != nil:
		return bulkChange{}, err
	case op.undoOf != nil:
		return bulkChange{}, errBulkUndoOfUndo
	case op.undoneBy != nil:
		return bulkChange{}, errBulkAlreadyUndone
	case len(op.result.Changed) == 0:
		return bulkChange{}, errBulkNothingToUndo
	}
	plan := &bulkUndoPlan{
		batchID:      batchID,
		ownersBefore: make(map[openapi_types.UUID]*openapi_types.UUID, len(op.result.Changed)),
		tasks:        map[openapi_types.UUID]bulkCreatedTask{},
		taggings:     map[openapi_types.UUID]openapi_types.UUID{},
		removals:     map[openapi_types.UUID]openapi_types.UUID{},
		stageMoves:   map[openapi_types.UUID]bulkStageBefore{},
	}
	items := make([]bulkapi.BulkItem, len(op.result.Changed))
	for i, outcome := range op.result.Changed {
		items[i] = bulkapi.BulkItem{Id: outcome.ID, Version: outcome.Version}
		plan.ownersBefore[outcome.ID] = outcome.OwnerBefore
		if outcome.TaskID != nil {
			plan.tasks[outcome.ID] = bulkCreatedTask{id: *outcome.TaskID, version: outcome.TaskVersion}
		}
		if outcome.RemovalID != nil {
			plan.removals[outcome.ID] = *outcome.RemovalID
		}
		if outcome.StageBefore != nil && outcome.StageHistoryID != nil {
			plan.stageMoves[outcome.ID] = bulkStageBefore{stage: ids.UUID(*outcome.StageBefore), history: ids.UUID(*outcome.StageHistoryID)}
		}
		if outcome.TaggableID != nil {
			plan.taggings[outcome.ID] = *outcome.TaggableID
		}
	}
	return bulkChange{
		recordType: op.recordType, verb: op.verb, items: items, listID: op.listID, tagID: op.tagID, undo: plan,
	}, nil
}

// undoOne reverses the change on one record.
func undoOne(
	ctx context.Context, tx pgx.Tx, target bulkTarget, change bulkChange, item bulkapi.BulkItem,
) (bulkApplied, bulkapi.BulkSkip, error) {
	var sample bulkapi.BulkSampleRow
	var leftBehind []storekit.LeftBehind
	var restored storekit.RestoreReport
	var err error
	switch {
	case isListVerb(change.verb):
		// The inverse membership change, through the same writer.
		return applyMembership(ctx, tx, target, change, item, change.verb == bulkapi.BulkVerbRemoveFromList)
	case isTagVerb(change.verb):
		return applyTagging(ctx, tx, target, change, item, change.verb == bulkapi.BulkVerbRemoveTag)
	case change.verb == bulkapi.BulkVerbCreateTask:
		return undoTask(ctx, tx, target, change, item)
	case change.verb == bulkapi.BulkVerbMoveStage:
		return undoStageMove(ctx, tx, target, change, item)
	}
	switch change.verb {
	case bulkapi.BulkVerbReassignOwner:
		var skip bulkapi.BulkSkip
		sample, skip, err = handBack(ctx, tx, target, change.undo, item)
		if err == nil && skip.Reason != "" {
			return bulkApplied{}, skip, nil
		}
	case bulkapi.BulkVerbArchive:
		var report storekit.RestoreReport
		var archiver bulkArchiver
		if archiver, err = archiverOf(target); err == nil {
			report, err = archiver.restore(ctx, tx, ids.UUID(item.Id), item.Version, change.pendingLinks)
		}
		// A restore leaves the owner as it was, so the live row names it for both sides.
		var back bulkRow
		if err == nil {
			back, err = target.lock(ctx, tx, ids.UUID(item.Id))
		}
		sample = bulkapi.BulkSampleRow{
			Id: item.Id, Label: report.Label,
			Before: bulkapi.BulkRecordState{OwnerId: (*openapi_types.UUID)(back.ownerID), Archived: true},
			After:  bulkapi.BulkRecordState{OwnerId: (*openapi_types.UUID)(back.ownerID)},
		}
		leftBehind = report.LeftBehind
		restored = report
	}
	if err != nil {
		skip, classifyErr := undoSkipFor(err)
		return bulkApplied{}, skip, classifyErr
	}
	applied, skip, err := appliedAt(ctx, tx, change.recordType, sample)
	applied.restored = restored
	if change.verb == bulkapi.BulkVerbArchive && skip.Reason == "" && err == nil {
		applied.restoredID = new(ids.UUID(item.Id))
	}
	for _, left := range leftBehind {
		applied.leftBehind = append(applied.leftBehind, bulkapi.BulkLeftBehind{
			Id: item.Id, Kind: bulkapi.BulkLeftBehindKind(left.Kind), RefId: openapi_types.UUID(left.ID),
		})
	}
	return applied, skip, err
}

// handBack gives one record back to the owner it had before the change.
func handBack(
	ctx context.Context, tx pgx.Tx, target bulkTarget, plan *bulkUndoPlan, item bulkapi.BulkItem,
) (bulkapi.BulkSampleRow, bulkapi.BulkSkip, error) {
	id := ids.UUID(item.Id)
	row, err := target.lock(ctx, tx, id)
	if err != nil {
		return bulkapi.BulkSampleRow{}, bulkapi.BulkSkip{}, err
	}
	if row.version != item.Version {
		return bulkapi.BulkSampleRow{}, skipped(bulkapi.BulkSkipReasonChangedSinceBatch), nil
	}
	before := plan.ownersBefore[item.Id]
	if before == nil {
		return bulkapi.BulkSampleRow{}, skipped(bulkapi.BulkSkipReasonNoPreviousOwner), nil
	}
	owner := ids.UUID(*before)
	if err := auth.EnsureAssignee(ctx, tx, owner); err != nil {
		return bulkapi.BulkSampleRow{}, bulkapi.BulkSkip{}, err
	}
	sample := bulkapi.BulkSampleRow{
		Id: item.Id, Label: row.label,
		Before: bulkapi.BulkRecordState{OwnerId: (*openapi_types.UUID)(row.ownerID)},
		After:  bulkapi.BulkRecordState{OwnerId: before},
	}
	reassigner, err := reassignerOf(target)
	if err != nil {
		return bulkapi.BulkSampleRow{}, bulkapi.BulkSkip{}, err
	}
	return sample, bulkapi.BulkSkip{}, reassigner.reassign(ctx, tx, id, ids.From[ids.UserKind](owner), item.Version)
}

// undoSkipFor is bulkSkipFor for an undo, where a version that moved means the
// record changed after the batch rather than after a preview.
func undoSkipFor(err error) (bulkapi.BulkSkip, error) {
	if errors.Is(err, apperrors.ErrVersionSkew) {
		return skipped(bulkapi.BulkSkipReasonChangedSinceBatch), nil
	}
	return bulkSkipFor(err)
}

// restoreSkip turns an un-archive's refusal into why the record was left alone.
func restoreSkip(refusal *storekit.RestoreRefusal) bulkapi.BulkSkip {
	switch refusal.Reason {
	case storekit.RestoreMerged:
		return skipped(bulkapi.BulkSkipReasonMerged)
	case storekit.RestoreErased:
		return skipped(bulkapi.BulkSkipReasonErased)
	case storekit.RestoreValueTaken:
		skip := skipped(bulkapi.BulkSkipReasonValueTaken)
		skip.Code = &refusal.Detail
		return skip
	case storekit.RestoreNotArchived:
		return skipped(bulkapi.BulkSkipReasonNoChange)
	}
	code, message := string(refusal.Reason), refusal.Error()
	return bulkapi.BulkSkip{Reason: bulkapi.BulkSkipReasonRefused, Code: &code, Message: &message}
}

// bulkLinks carries the links an undo's restores left behind because the
// record at their other end was still archived. Rows are restored in id order,
// so when two records of one change were linked, the earlier restore finds the
// later one archived; the later restore tries the link again once it is live.
type bulkLinks struct {
	pending  []storekit.LeftBehind
	relinked map[ids.UUID]bool
}

// settle takes one committed restore: what it brought back leaves the pending
// set, and the links it left behind join it.
func (l *bulkLinks) settle(report storekit.RestoreReport) {
	if l.relinked == nil {
		l.relinked = map[ids.UUID]bool{}
	}
	for _, id := range report.Relinked {
		l.relinked[id] = true
	}
	pending := l.pending[:0]
	for _, link := range l.pending {
		if !l.relinked[link.ID] {
			pending = append(pending, link)
		}
	}
	for _, left := range report.LeftBehind {
		if left.Kind == string(bulkapi.BulkLeftBehindKindRelationship) {
			pending = append(pending, left)
		}
	}
	l.pending = pending
}

// stillBehind drops from left what a later restore brought back.
func (l *bulkLinks) stillBehind(left []bulkapi.BulkLeftBehind) []bulkapi.BulkLeftBehind {
	out := left[:0]
	for _, entry := range left {
		if !l.relinked[ids.UUID(entry.RefId)] {
			out = append(out, entry)
		}
	}
	return out
}
