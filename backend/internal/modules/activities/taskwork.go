// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The right to work on a task's records follows the task. While an open task
// is assigned to a member, that member may change the records it is linked to.
// The right is no wider than the giver's own at hand-over: each link stores the
// giver (activity_link.work_given_by) only for a record the giver could change.
// platform/auth reads it in the one write rule (workGivers.arm). A reassignment
// clears it in the database. A close, an archive or an unlink ends it by
// itself, because the rule reads an open task.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// subjectUser is the grant subject type of a member, as record_grant spells it.
const subjectUser = "user"

// TaskWork is a task that has just passed the right to work on some of its
// records to its new assignee.
type TaskWork struct {
	Task     commonapi.Activity
	Giver    ids.UserID
	Assignee ids.UserID
	Records  []TaskWorkRecord
}

// TaskWorkRecord is one record the assignee may now change.
type TaskWorkRecord struct {
	EntityType string
	ID         ids.UUID
}

// TaskWorkHook runs in the transaction that wrote the hand-over, so what it
// writes commits or rolls back with it. Compose supplies it, because telling a
// record's owner reaches the notices module.
type TaskWorkHook func(ctx context.Context, tx pgx.Tx, work TaskWork) error

// WithTaskWork wires what happens in the hand-over's transaction after the
// grant is written.
func (s *Store) WithTaskWork(hook TaskWorkHook) *Store {
	s.taskWork = hook
	return s
}

// WithTaskWork hands the hook to the handlers' store.
func (h Handlers) WithTaskWork(hook TaskWorkHook) Handlers {
	h.store.WithTaskWork(hook)
	return h
}

// passTaskWork records which links of a task that just changed hands the giver
// could change. It audits each record the assignee gains as a share, and the
// hook tells the owners. The system and a member who keeps the task pass nothing.
func (s *Store) passTaskWork(ctx context.Context, tx pgx.Tx, task commonapi.Activity) error {
	if task.Kind != commonapi.ActivityKindTask || task.AssigneeId == nil || (task.IsDone != nil && *task.IsDone) {
		return nil
	}
	actor, ok := principal.Actor(ctx)
	assignee := ids.From[ids.UserKind](ids.UUID(*task.AssigneeId))
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID.IsZero() || actor.UserID == assignee.UUID {
		return nil
	}
	records, err := stampTaskLinks(ctx, tx, ids.UUID(task.Id), actor.UserID)
	if err != nil || len(records) == 0 {
		return err
	}
	if err := auditTaskWork(ctx, tx, task, actor.UserID, assignee.UUID, records); err != nil {
		return err
	}
	if s.taskWork == nil {
		return nil
	}
	return s.taskWork(ctx, tx, TaskWork{Task: task, Giver: ids.From[ids.UserKind](actor.UserID), Assignee: assignee, Records: records})
}

// auditTaskWork writes one audit row per record, which puts the grant in each
// record's history. One more row on the task carries the single event, so a
// subscriber hears of the hand-over once however many records it reaches.
func auditTaskWork(ctx context.Context, tx pgx.Tx, task commonapi.Activity, giver, assignee ids.UUID, records []TaskWorkRecord) error {
	share := map[string]any{"subject_type": subjectUser, "subject_id": assignee, "access": "write", "granted_by": giver}
	gained := make([]map[string]any, 0, len(records))
	for _, record := range records {
		if _, err := storekit.AuditWithEvidence(ctx, tx, "record_share", record.EntityType, record.ID, nil, share,
			map[string]any{"task_id": task.Id}); err != nil {
			return fmt.Errorf("activities: auditing the work a task passed on: %w", err)
		}
		gained = append(gained, map[string]any{fieldEntityType: record.EntityType, fieldEntityID: record.ID})
	}
	auditID, err := storekit.AuditWithEvidence(ctx, tx, "record_share", "activity", ids.UUID(task.Id), nil, share,
		map[string]any{"records": gained})
	if err != nil {
		return fmt.Errorf("activities: auditing the work a task passed on: %w", err)
	}
	held := eventsapi.PublicEventActivityUpdated{ChangedFields: eventsapi.PublicEventActivityChangedFields{AssigneeId: task.AssigneeId}}
	if err := storekit.EmitEvent(ctx, tx, auditID, ids.UUID(task.Id), held); err != nil {
		return fmt.Errorf("activities: announcing the work a task passed on: %w", err)
	}
	return nil
}

// stampTaskLinks stores the giver on each link of the task whose record the
// giver may change, and returns those records. The database cleared every
// stamp when the assignee changed, so nothing older survives to be read as
// this hand-over's.
func stampTaskLinks(ctx context.Context, tx pgx.Tx, task ids.UUID, giver ids.UUID) ([]TaskWorkRecord, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	taskPos, giverPos := arg(task), arg(giver)
	mayChange, err := auth.TaskLinkGiverClause(ctx, "l", arg)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		UPDATE activity_link l SET work_given_by = $%d
		 WHERE l.activity_id = $%d AND l.work_given_by IS NULL AND %s
		RETURNING l.entity_type, coalesce(l.contact_id, l.company_id, l.deal_id, l.lead_id, l.project_id)`,
		giverPos, taskPos, mayChange), args...)
	if err != nil {
		return nil, fmt.Errorf("activities: recording the work a task passes on: %w", err)
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TaskWorkRecord])
	if err != nil {
		return nil, fmt.Errorf("activities: recording the work a task passes on: %w", err)
	}
	return records, nil
}

// afterAssigneeChange runs the update's hook when the patch gave the task a new
// holder, and does nothing for a writer that set none.
func (in UpdateActivityInput) afterAssigneeChange(ctx context.Context, tx pgx.Tx, before, after commonapi.Activity) error {
	if in.onAssigneeChanged == nil || sameHolder(before.AssigneeId, after.AssigneeId) {
		return nil
	}
	return in.onAssigneeChanged(ctx, tx, after)
}

func sameHolder(before, after *openapi_types.UUID) bool {
	if before == nil || after == nil {
		return before == after
	}
	return *before == *after
}
