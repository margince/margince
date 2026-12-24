// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// activityEntity is the RBAC object a task is read under.
const activityEntity = "activity"

// contactTaskCTEs renders the open current tasks linked to contacts and the
// subset of them the caller may open, each computed once for the statement.
// among narrows the contacts the caller may read, over contact. Empty reads all.
func contactTaskCTEs(ctx context.Context, among string, arg func(any) int) (string, error) {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return "", err
	}
	scope, err := auth.ScopeClauseFor(ctx, contactEntity, "contact", arg)
	if err != nil {
		return "", err
	}
	// An unbounded reader has no scope clause.
	bounds := slices.DeleteFunc([]string{scope, among}, func(clause string) bool { return clause == "" })
	linked := "l.contact_id IS NOT NULL"
	if len(bounds) > 0 {
		linked = "l.contact_id IN (SELECT contact.id FROM contact WHERE " + strings.Join(bounds, " AND ") + ")"
	}
	work, err := leadTaskWorkSQL(ctx, arg)
	if err != nil {
		return "", err
	}
	open := leadOpenTasksSQL(linked, "l.contact_id, ", work, "true")
	readable, err := auth.ContentReadableActivitiesSQL(ctx, "SELECT id FROM "+contactTaskTable, arg)
	if err != nil {
		return "", err
	}
	return contactTaskTable + ` AS MATERIALIZED (SELECT task.contact_id, task.id, task.created_at, task.due_order, task.due, task.descriptor FROM ` + open + `), ` +
		readableTaskTable + " AS MATERIALIZED (" + readable + ")", nil
}

// The tables contactTaskCTEs renders.
const (
	contactTaskTable  = "contact_task"
	readableTaskTable = "readable_task"
)

// contactOpenTasksSQL is the contact's open current tasks, a task readable when
// it is in readable_task. The count, the next task and the sort order all read
// it, so none of them speaks of a task the caller cannot open. The statement
// must carry contactTaskCTEs.
func contactOpenTasksSQL() string {
	return `(SELECT ct.id, ct.created_at, ct.due_order, ct.due, ct.descriptor, ` +
		auth.ContentReadableMember("ct.id", readableTaskTable) + ` AS readable
	   FROM ` + contactTaskTable + ` ct WHERE ct.contact_id = contact.id) task`
}

// orderByContactNextTaskDue orders by the deadline the Next task cell prints. A
// contact with no task the caller may open orders by none, which the list's
// ORDER BY already puts last.
func orderByContactNextTaskDue(ctx context.Context, _ func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, activityEntity) {
		return "NULL::timestamptz", nil
	}
	return nextTaskDueSQL(contactOpenTasksSQL()), nil
}

// withReadableTasks is the CTEs orderByContactNextTaskDue reads, none when the
// caller holds no activity grant and the order is a constant.
func withReadableTasks(ctx context.Context, arg func(any) int) (string, error) {
	if !auth.ReadGranted(ctx, activityEntity) {
		return "", nil
	}
	return contactTaskCTEs(ctx, "", arg)
}

// attachContactNextTasks fills the lead rows' next-task fields on a page of
// contacts, in one statement for the page. A caller with no activity grant gets
// none of them.
func attachContactNextTasks(ctx context.Context, tx pgx.Tx, contacts []commonapi.Contact) error {
	if err := auth.Require(ctx, contactEntity, principal.ActionRead); err != nil {
		return err
	}
	if len(contacts) == 0 || !auth.ReadGranted(ctx, activityEntity) {
		return nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	contactIDs := make([]ids.UUID, len(contacts))
	for i, c := range contacts {
		contactIDs[i] = ids.UUID(c.Id)
	}
	page := fmt.Sprintf("$%d::uuid[]", arg(contactIDs))
	ctes, err := contactTaskCTEs(ctx, "contact.id = ANY("+page+")", arg)
	if err != nil {
		return err
	}
	query := `WITH ` + ctes + ` SELECT contact.id, ` + taskSummarySQL(contactOpenTasksSQL(), "count(*) FILTER (WHERE task.readable)") + `
		FROM contact WHERE contact.id = ANY(` + page + `)`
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
