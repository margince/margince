// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// Taking an unassigned task: the one change to a task that a reader with no
// write authority over it may make. The task has no holder to protect, so any
// seat that can see it and may work tasks may become its holder.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// TaskTaken is a task that has just been taken, with the seat that took it.
type TaskTaken struct {
	Task  commonapi.Activity
	Taker ids.UserID
}

// TaskTakenHook runs inside the transaction that wrote the take, so what it
// writes commits or rolls back with the assignment. Compose supplies it,
// because telling the record's owner reaches the notices module.
type TaskTakenHook func(ctx context.Context, tx pgx.Tx, taken TaskTaken) error

// WithTaskTaken wires what happens in the take's transaction after the
// assignee is written.
func (s *Store) WithTaskTaken(hook TaskTakenHook) *Store {
	s.taskTaken = hook
	return s
}

// WithTaskTaken hands the hook to the handlers' store.
func (h Handlers) WithTaskTaken(hook TaskTakenHook) Handlers {
	h.store.WithTaskTaken(hook)
	return h
}

// TakeTask makes the caller the assignee of an open task nobody holds, pinned
// to the version the caller saw. It rides the patch writer. The seat check, the
// audit row and the activity.updated event are the ones a reassignment writes.
// Only the write-authority arm differs (admitWriter).
//
// Two takers of one version are serialized by the row lock. The second finds
// the task held and is refused with a conflict.
func (s *Store) TakeTask(ctx context.Context, id ids.ActivityID, version int64) (commonapi.Activity, error) {
	if err := MayTakeTasks(ctx); err != nil {
		return commonapi.Activity{}, err
	}
	actor, _ := principal.Actor(ctx)
	taker := new(ids.From[ids.UserKind](actor.UserID))
	at := s.now()
	in := UpdateActivityInput{AssigneeID: taker, IfVersion: &version, takesUnassigned: true, recordedAt: &at, recordZone: s.recordZone}
	var out commonapi.Activity
	err := s.txRetryingLockCycles(ctx, pgx.ReadCommitted, func(tx pgx.Tx) error {
		if err := admitTake(ctx, tx, id); err != nil {
			return err
		}
		var err error
		out, err = updateActivityInTx(ctx, tx, id, in)
		if err == nil && s.taskTaken != nil {
			err = s.taskTaken(ctx, tx, TaskTaken{Task: out, Taker: *taker})
		}
		return err
	})
	if err != nil {
		return out, err
	}
	return out, s.attachCustomValues(ctx, &out)
}

// admitWriter is the write-authority arm of a patch. A take asks only that the
// caller can read the live row, because it changes nothing a colleague holds.
func (in UpdateActivityInput) admitWriter(ctx context.Context, tx pgx.Tx, id ids.ActivityID, held bool) error {
	if in.takesUnassigned {
		return auth.EnsureActivityContentVisibleLive(ctx, tx, id.UUID)
	}
	err := auth.EnsureActivityWritableIn(ctx, tx, id.UUID, !held)
	if held || !errors.Is(err, apperrors.ErrNotFound) && !errors.Is(err, apperrors.ErrPermissionDenied) ||
		!in.isReplyTaskPatch() || MayTakeTasks(ctx) != nil {
		return err
	}
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, id.UUID); err != nil {
		return err
	}
	current, readErr := readActivity(ctx, tx, id, storekit.LiveOnly)
	if readErr != nil {
		return readErr
	}
	if !isBusinessReply(current) {
		return err
	}
	return in.admitBusinessReplyPatch(ctx, tx, current, held)
}

var (
	// errReplyTaskPatchRefused refuses a patch to a business reply task that is
	// not one of the three in admitBusinessReplyPatch.
	errReplyTaskPatchRefused = fmt.Errorf("%w: a business reply task can only be marked done, reopened, or passed on by its holder", apperrors.ErrConflict)
	// errReplyTaskReceiverNotReader refuses passing a reply task to a member
	// who does not read its business account. A handover keeps such a task.
	errReplyTaskReceiverNotReader = fmt.Errorf("%w: the new assignee must read the business account", apperrors.ErrInvalidArgument)
	errReplyTaskConversationOpen  = fmt.Errorf("%w: a newer reply task is already open for this conversation", apperrors.ErrConflict)
)

// isReplyTaskPatch is true for the three patches a reply task admits: mark
// done, reopen, and a new assignee.
func (in UpdateActivityInput) isReplyTaskPatch() bool {
	return in.onlyMarksTaskDone() || in.onlyReopensTask() || in.onlyChangesAssignee()
}

// admitBusinessReplyPatch lets a reader of the account mark a reply task done
// or reopen it, and lets its holder pass it to another reader. A reopen keeps
// one open task per conversation.
func (in UpdateActivityInput) admitBusinessReplyPatch(ctx context.Context, tx pgx.Tx, task commonapi.Activity, held bool) error {
	if held || !isBusinessReply(task) || in.takesUnassigned {
		return nil
	}
	actor, _ := principal.Actor(ctx)
	if in.handsOutReply && actor.Type == principal.PrincipalSystem {
		return nil
	}
	if !in.isReplyTaskPatch() {
		return errReplyTaskPatchRefused
	}
	if actor.Type == principal.PrincipalSystem {
		return nil
	}
	if in.onlyChangesAssignee() {
		return in.admitReplyTaskReceiver(ctx, tx, task, actor)
	}
	if err := MayTakeTasks(ctx); err != nil || !in.onlyReopensTask() {
		return err
	}
	return refuseReopenBesideOpenReply(ctx, tx, ids.UUID(task.Id))
}

// admitReplyTaskReceiver admits a new assignee for a reply task who reads its
// account. The caller holds the task, or hands over the holder's work.
func (in UpdateActivityInput) admitReplyTaskReceiver(ctx context.Context, tx pgx.Tx, task commonapi.Activity, actor principal.Principal) error {
	if !in.handsOverWork {
		if err := MayTakeTasks(ctx); err != nil {
			return err
		}
		if task.AssigneeId == nil || ids.UUID(*task.AssigneeId) != actor.UserID {
			return errReplyTaskPatchRefused
		}
	}
	var reads bool
	err := tx.QueryRow(ctx, fmt.Sprintf("SELECT (%s) FROM activity task WHERE task.id = @reply_task AND task.archived_at IS NULL",
		businessReplyReaderSQL(replyTaskAlias, "@receiver::uuid")),
		pgx.StrictNamedArgs{replyTaskArg: ids.UUID(task.Id), "receiver": in.AssigneeID.UUID}).Scan(&reads)
	if err != nil {
		return err
	}
	if !reads {
		return errReplyTaskReceiverNotReader
	}
	return nil
}

// admitTake locks the task and admits the take only for a reader who can see it.
// The task must still be open and held by nobody. A task the reader cannot see is
// not found before anything else is said about it. An archived one they can see
// is refused as archived.
func admitTake(ctx context.Context, tx pgx.Tx, id ids.ActivityID) error {
	if err := auth.EnsureActivityContentVisible(ctx, tx, id.UUID); err != nil {
		return err
	}
	if err := auth.RefuseArchived(ctx, tx, "activity", id.UUID); err != nil {
		return err
	}
	// An archive that commits between the refusal and the lock is refused as
	// archived too.
	if _, err := storekit.LockRow(ctx, tx, "activity", id.UUID, storekit.LiveOnly); err != nil {
		return auth.ArchivedOrHidden(ctx, tx, "activity", id.UUID, err)
	}
	if err := auth.EnsureActivityContentVisibleLive(ctx, tx, id.UUID); err != nil {
		return err
	}
	current, err := readActivity(ctx, tx, id, storekit.LiveOnly)
	if err != nil {
		return err
	}
	if isBusinessReply(current) && current.AssigneeId != nil {
		var currentClaim bool
		if err := tx.QueryRow(ctx, fmt.Sprintf("SELECT (%s) FROM activity task WHERE task.id = @reply_task", businessReplyReaderSQL(replyTaskAlias, "task.assignee_id")), pgx.StrictNamedArgs{replyTaskArg: id.UUID}).Scan(&currentClaim); err != nil {
			return err
		}
		if !currentClaim {
			current.AssigneeId = nil
		}
	}
	return refuseUntakeable(current)
}

func isBusinessReply(task commonapi.Activity) bool {
	return task.SourceSystem != nil && *task.SourceSystem == provenance.BusinessReplyTaskSource
}

const (
	replyTaskAlias = "task"
	replyTaskArg   = "reply_task"
)

// businessReplyReaderSQL is true when seat reads the live business account of
// the reply task aliased task. A task of an ended account goes to nobody.
func businessReplyReaderSQL(task, seat string) string {
	return fmt.Sprintf(`EXISTS (
		SELECT 1 FROM channel_connection account JOIN capture_connection reply_claim_box ON reply_claim_box.id = account.seat_id
		WHERE account.id = %s.business_chat_link_id AND account.archived_at IS NULL
		  AND account.status IN ('connected', 'reauth_required') AND %s)`, task, auth.SeatReadsSharedMailboxSQL("reply_claim_box", seat))
}

// TakeableTask reports whether a stored activity is an open task nobody holds
// and no writer routes. A website-inquiry task keeps its own flow, which also
// hands on its lead. The Worklist offers "Take it" by this same rule.
func TakeableTask(task commonapi.Activity) bool {
	if task.Kind != commonapi.ActivityKindTask || task.AssigneeId != nil || (task.IsDone != nil && *task.IsDone) {
		return false
	}
	if task.SourceSystem == nil {
		return true
	}
	if provenance.RoutedTaskSource(*task.SourceSystem) {
		return false
	}
	return task.SourceId == nil || !provenance.IsWebsiteInquiryTask(*task.SourceSystem, *task.SourceId)
}

// MayTakeTasks is the seat rule of a take, shared by the endpoint and the
// Worklist's offer. It asks for a human on a full seat whose role may change
// tasks. It skips the row-write check, because a task nobody holds has no
// owner to protect.
func MayTakeTasks(ctx context.Context) error {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || !actor.SeatType.CanMutate() {
		return apperrors.ErrPermissionDenied
	}
	return nil
}

func refuseUntakeable(current commonapi.Activity) error {
	if !TakeableTask(current) {
		return apperrors.ErrConflict
	}
	return nil
}

// TakeTask serves POST /activities/{id}/take. It needs If-Match.
func (h Handlers) TakeTask(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ activitiesapi.TakeTaskParams) {
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if version == nil {
		writeStoreErr(w, r, apperrors.ErrInvalidArgument)
		return
	}
	out, err := h.store.TakeTask(r.Context(), pathID[ids.ActivityKind](id), *version)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
