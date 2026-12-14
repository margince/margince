// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// activityEntity is the RBAC object a task is read under.
const activityEntity = "activity"

// contactOpenTasksSQL is the open current tasks linked to the contact, with a
// task readable when its own gate admits the caller. The count, the next task
// and the sort order all read it, so none of them speaks of a task the caller
// cannot open.
func contactOpenTasksSQL(ctx context.Context, arg func(any) int) (string, error) {
	work, err := leadTaskWorkSQL(ctx, arg)
	if err != nil {
		return "", err
	}
	readable, err := auth.ActivityContentClause(ctx, "a", arg)
	if err != nil {
		return "", err
	}
	return leadOpenTasksSQL("l.contact_id = contact.id", work, readable), nil
}

// orderByContactNextTaskDue orders by the deadline the Next task cell prints. A
// contact with no task the caller may open orders by none, which the list's
// ORDER BY already puts last.
func orderByContactNextTaskDue(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, activityEntity) {
		return "NULL::timestamptz", nil
	}
	tasks, err := contactOpenTasksSQL(ctx, arg)
	if err != nil {
		return "", err
	}
	return nextTaskDueSQL(tasks), nil
}

// attachContactNextTasks fills the lead rows' next-task fields on a page of
// contacts, in one statement for the page. A caller with no activity grant gets
// none of them.
func attachContactNextTasks(ctx context.Context, tx pgx.Tx, contacts []crmcontracts.Contact) error {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return err
	}
	if len(contacts) == 0 || !auth.ReadGranted(ctx, activityEntity) {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	tasks, err := contactOpenTasksSQL(ctx, arg)
	if err != nil {
		return err
	}
	contactIDs := make([]ids.UUID, len(contacts))
	for i, c := range contacts {
		contactIDs[i] = ids.UUID(c.Id)
	}
	query := `SELECT contact.id, ` + taskSummarySQL(tasks, "count(*) FILTER (WHERE task.readable)") + `
		FROM contact WHERE contact.id = ANY($` + fmt.Sprint(arg(contactIDs)) + `::uuid[])`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("read the contacts' next tasks: %w", err)
	}
	defer rows.Close()
	type summary struct {
		open int
		next []byte
		due  *time.Time
	}
	found := make(map[openapi_types.UUID]summary, len(contacts))
	for rows.Next() {
		var id ids.UUID
		var s summary
		if err := rows.Scan(&id, pgtype.CompositeFields{&s.open, &s.next, &s.due}); err != nil {
			return err
		}
		found[openapi_types.UUID(id)] = s
	}
	if err := rows.Err(); err != nil {
		return err
	}
	reader := systemtext.Locale(ctx)
	for i := range contacts {
		s := found[contacts[i].Id]
		open := s.open
		contacts[i].OpenTaskCount = &open
		task, subject, err := decodeNextTask(s.next, reader)
		if err != nil {
			return err
		}
		if task == nil {
			continue
		}
		contacts[i].NextTaskSubject, contacts[i].NextTaskDueAt = subject, s.due
		contacts[i].NextTaskDueHasTime = new(task.DueHasTime && s.due != nil)
		contacts[i].NextTaskDueIntent = task.DueIntent
	}
	return nil
}
