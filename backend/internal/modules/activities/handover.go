// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// OpenTasksAssignedTo counts the open tasks from holds that the caller can see.
// A task whose linked records the caller cannot read is not theirs to count or
// move, as for every other activity read.
func (s *Store) OpenTasksAssignedTo(ctx context.Context, tx pgx.Tx, from ids.UserID) (int, error) {
	candidates, err := openTasksAssignedTo(ctx, tx, from)
	return len(candidates), err
}

// HandOverOpenTasksTx gives every open task from holds, that the caller may
// change, to the receiver, and answers how many moved. Each task moves through
// the ordinary update write and gets its audit row and event. A task the caller
// may not write stays where it is. A caller without the update grant moves none,
// so the records of the same handover still move.
//
// The receiver must hold work as for a single reassignment: a live human seat,
// not an agent.
func (s *Store) HandOverOpenTasksTx(ctx context.Context, tx pgx.Tx, from, to ids.UserID) (int, error) {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return 0, nilIfDenied(err)
	}
	candidates, err := openTasksAssignedTo(ctx, tx, from)
	if err != nil {
		return 0, err
	}
	moved, _, err := s.handOverTasks(ctx, tx, candidates, from, to)
	return moved, err
}

// RecordLink names the contact or company a task is filed under.
type RecordLink struct {
	EntityType string
	ID         ids.UUID
}

// RecordTasks is what handing on a record's open tasks did, or would do.
type RecordTasks struct {
	Moved, Kept int
}

// HandOverRecordTasksTx is HandOverOpenTasksTx for the open tasks from holds
// on one record, by the rule recordTasksTx states. A task the rule keeps, or
// whose own write refuses the move, stays with from and is counted in Kept.
func (s *Store) HandOverRecordTasksTx(ctx context.Context, tx pgx.Tx, record RecordLink, from, to ids.UserID) (RecordTasks, error) {
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return RecordTasks{}, nilIfDenied(err)
	}
	held, err := recordTasksTx(ctx, tx, record, from, to)
	if err != nil {
		return RecordTasks{}, err
	}
	var moving []ids.UUID
	out := RecordTasks{}
	for _, task := range held {
		if task.Moves {
			moving = append(moving, task.ID)
		} else {
			out.Kept++
		}
	}
	moved, refused, err := s.handOverTasks(ctx, tx, moving, from, to)
	out.Moved, out.Kept = moved, out.Kept+refused
	return out, err
}

// CountRecordTasksHeldByTx answers what HandOverRecordTasksTx would do with
// the open tasks holder holds on one record, handed to receiver.
func (s *Store) CountRecordTasksHeldByTx(ctx context.Context, tx pgx.Tx, record RecordLink, holder, receiver ids.UserID) (RecordTasks, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return RecordTasks{}, err
	}
	held, err := recordTasksTx(ctx, tx, record, holder, receiver)
	if err != nil {
		return RecordTasks{}, err
	}
	var out RecordTasks
	for _, task := range held {
		if task.Moves {
			out.Moved++
		} else {
			out.Kept++
		}
	}
	return out, nil
}

// recordTask is one open task the holder holds on the record.
type recordTask struct {
	ID    ids.UUID
	Moves bool
}

// recordTasksTx reads the open tasks holder holds on one record, and whether
// each goes with it. Only a task whose every link names this record goes. A
// task also filed under another record is that record's business too. A
// business reply task goes only to a reader of its account. It reads every such
// task: the count goes onto a card only the holder reads, and each move passes
// its own write gate.
func recordTasksTx(ctx context.Context, tx pgx.Tx, record RecordLink, holder, receiver ids.UserID) ([]recordTask, error) {
	column, ok := recordLinkColumns[record.EntityType]
	if !ok {
		return nil, fmt.Errorf("activities: tasks are not filed under a %q", record.EntityType)
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT a.id, (a.source_system IS DISTINCT FROM @reply_source OR %[2]s) AND NOT EXISTS (SELECT 1 FROM activity_link o WHERE o.activity_id = a.id
		         AND (o.entity_type <> @entity OR o.%[1]s IS DISTINCT FROM @record))
		  FROM activity a
		 WHERE a.kind = 'task' AND NOT a.is_done AND a.archived_at IS NULL AND a.assignee_id = @task_holder
		   AND EXISTS (SELECT 1 FROM activity_link l
		                WHERE l.activity_id = a.id AND l.entity_type = @entity AND l.%[1]s = @record)
		 ORDER BY a.id`, column, businessReplyReaderSQL("a", "@receiver::uuid")), pgx.StrictNamedArgs{
		"task_holder": holder, "entity": record.EntityType, "record": record.ID, "reply_source": provenance.BusinessReplyTaskSource, "receiver": receiver,
	})
	if err != nil {
		return nil, fmt.Errorf("activities: reading a record's open tasks: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[recordTask])
	if err != nil {
		return nil, fmt.Errorf("activities: reading a record's open tasks: %w", err)
	}
	return found, nil
}

// handOverTasks moves each task through the ordinary update write. A task its
// write refuses stays where it is and is counted as kept. So does a business
// reply task whose receiver does not read its account. The team can take it
// once its holder stops reading the account (admitTake).
func (s *Store) handOverTasks(ctx context.Context, tx pgx.Tx, candidates []ids.UUID, from, to ids.UserID) (moved, kept int, err error) {
	at := s.now()
	for _, id := range candidates {
		held, err := stillHeldBy(ctx, tx, id, from)
		if err != nil {
			return 0, 0, err
		}
		if !held {
			kept++
			continue
		}
		in := UpdateActivityInput{AssigneeID: &to, recordedAt: &at, recordZone: s.recordZone, onAssigneeChanged: s.passTaskWork, handsOverWork: true}
		_, err = updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](id), in)
		if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) ||
			errors.Is(err, errReplyTaskReceiverNotReader) {
			kept++
			continue
		}
		if err != nil {
			return 0, 0, fmt.Errorf("activities: handing task %s to its new assignee: %w", id, err)
		}
		moved++
	}
	return moved, kept, nil
}

// stillHeldBy locks the task and reports whether from still holds it open. The
// candidates were read without a lock, so a task passed on or finished since
// stays where that write put it.
func stillHeldBy(ctx context.Context, tx pgx.Tx, id ids.UUID, from ids.UserID) (bool, error) {
	err := tx.QueryRow(ctx, `SELECT 1 FROM activity
		 WHERE id = @task AND assignee_id = @task_holder AND NOT is_done AND archived_at IS NULL FOR UPDATE`,
		pgx.StrictNamedArgs{"task": id, "task_holder": from}).Scan(new(int))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("activities: locking a task to hand over: %w", err)
	}
	return true, nil
}

// nilIfDenied reads a missing grant as nothing to hand over, and passes any
// other failure on.
func nilIfDenied(err error) error {
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return nil
	}
	return err
}

// openTasksAssignedTo selects the live, undone tasks assigned to from that the
// caller may read.
func openTasksAssignedTo(ctx context.Context, tx pgx.Tx, from ids.UserID) ([]ids.UUID, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, nilIfDenied(err)
	}
	args := []any{from}
	arg := func(v any) int { args = append(args, v); return len(args) }
	content, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT a.id FROM activity a
		 WHERE a.kind = 'task' AND NOT a.is_done AND a.archived_at IS NULL
		   AND a.assignee_id = $1 AND (%s)
		 ORDER BY a.id`, content), args...)
	if err != nil {
		return nil, fmt.Errorf("activities: reading the open tasks to hand over: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, fmt.Errorf("activities: reading the open tasks to hand over: %w", err)
	}
	return found, nil
}

// recordLinkColumns are the activity_link columns that name a contact or a
// company, keyed by the link's entity type.
var recordLinkColumns = map[string]string{"contact": "contact_id", linkEntityCompany: "company_id"}
