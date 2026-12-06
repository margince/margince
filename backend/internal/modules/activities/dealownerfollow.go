// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
)

// dealFollowActor is the principal the hand-over writes as. The member who
// changed the deal's owner may hold no right to the tasks that move with it.
const dealFollowActor = "system:deal-owner-follow"

// dealFollowSources are the sources whose tasks go to a deal's owner when they
// are written: the system tasks a lead follows, and the overnight follow-up.
// A decision a manager recorded names its own assignee, so it is not here.
func dealFollowSources() []string {
	return append(slices.Clone(systemTaskSources), provenance.OvernightReconcileSource)
}

// FollowDealSystemTasksTx moves a deal's open system tasks from its previous
// owner to the new one, in the transaction that changes the owner. It answers
// how many moved.
//
// Only a task still held by `from` moves; one somebody gave to a colleague
// stays. A deal that ends with no owner moves nothing. A new owner who cannot
// hold work leaves every task where it is, and the owner change goes on.
func FollowDealSystemTasksTx(ctx context.Context, tx pgx.Tx, dealID ids.UUID, from, to *ids.UUID) (int, error) {
	if to == nil || (from != nil && *from == *to) {
		return 0, nil
	}
	ctx = principal.WithActor(ctx, principal.Principal{Type: principal.PrincipalSystem, ID: dealFollowActor})
	return moveDealSystemTasks(ctx, tx, dealID, ids.From[ids.UserKind](*to), func(arg func(any) int) string {
		return fmt.Sprintf("a.assignee_id IS NOT DISTINCT FROM $%d", arg(from))
	})
}

// RepairDealSystemTasksTx moves every open system task of a deal that sits
// with a previous owner of the deal to its current one. It is the same move as
// FollowDealSystemTasksTx, found from the deal's audit history, for an owner
// change whose move did not happen.
func RepairDealSystemTasksTx(ctx context.Context, tx pgx.Tx, dealID, owner ids.UUID) (int, error) {
	return moveDealSystemTasks(ctx, tx, dealID, ids.From[ids.UserKind](owner), func(arg func(any) int) string {
		return "a.assignee_id IN (" + previousOwnersSQL(fmt.Sprintf("$%d", arg(dealID))) + ")"
	})
}

// RepairDealSystemTasks is RepairDealSystemTasksTx in a transaction of its own.
func (s *Store) RepairDealSystemTasks(ctx context.Context, dealID, owner ids.UUID) (int, error) {
	moved := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		moved, err = RepairDealSystemTasksTx(ctx, tx, dealID, owner)
		return err
	})
	return moved, err
}

// previousOwnersSQL selects every owner the deal has had before its current
// one. deal is a SQL expression naming the deal.
func previousOwnersSQL(deal string) string {
	return `SELECT (h.before->>'owner_id')::uuid FROM audit_log h
		 WHERE h.entity_type = 'deal' AND h.entity_id = ` + deal + ` AND h.before->>'owner_id' IS NOT NULL`
}

// openDealSystemTasksSQL is the condition on activity alias "a" for an open,
// live task the system filed, linked to the deal that deal names.
func openDealSystemTasksSQL(arg func(any) int, deal string) string {
	return fmt.Sprintf(`a.id IN (SELECT activity_id FROM activity_link WHERE deal_id = %s)
		   AND a.kind = $%d AND %s AND (a.captured_by = $%d OR a.captured_by LIKE $%d)
		   AND a.is_done = false AND a.archived_at IS NULL`,
		deal, arg(string(crmcontracts.ActivityKindTask)), systemWorkSQL("a", fmt.Sprintf("$%d", arg(dealFollowSources()))),
		arg(systemCapturedBy), arg(systemCapturedByPattern))
}

// moveDealSystemTasks reassigns to owner the deal's open system tasks that
// holder admits. The tasks are locked first, so the write cannot lose a race
// with an edit and needs no version.
func moveDealSystemTasks(
	ctx context.Context, tx pgx.Tx, dealID ids.UUID, owner ids.UserID, holder func(arg func(any) int) string,
) (int, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	rows, err := tx.Query(ctx, fmt.Sprintf(`
		SELECT a.id FROM activity a
		 WHERE %s AND a.assignee_id IS DISTINCT FROM $%d AND %s
		 ORDER BY a.id FOR UPDATE OF a`,
		openDealSystemTasksSQL(arg, fmt.Sprintf("$%d", arg(dealID))), arg(owner), holder(arg)), args...)
	if err != nil {
		return 0, fmt.Errorf("activities: selecting the deal's system tasks: %w", err)
	}
	tasks, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return 0, fmt.Errorf("activities: reading the deal's system tasks: %w", err)
	}
	if len(tasks) == 0 {
		return 0, nil
	}
	// Asked before the first write, because a refused write would abort the caller's transaction.
	if err := ensureAssigneeCanHoldWork(ctx, tx, &owner); err != nil {
		if _, refused := errors.AsType[*auth.AssigneeNotAllowedError](err); refused {
			return 0, nil
		}
		return 0, err
	}
	for _, id := range tasks {
		if _, err := updateActivityInTx(ctx, tx, ids.From[ids.ActivityKind](id), UpdateActivityInput{AssigneeID: &owner}); err != nil {
			return 0, fmt.Errorf("activities: handing system task %s to the deal's owner: %w", id, err)
		}
	}
	return len(tasks), nil
}

// DealOwnerSystemTasksDataTask moves the open system tasks that stayed with a
// deal's previous owner to the deal's current owner. Owner changes made before
// the move ran with the change left them there.
func DealOwnerSystemTasksDataTask() datatask.Task {
	return datatask.Task{
		ID: "core/1796515200_system_tasks_follow_deal_owner", Version: 1,
		Title:    systemtext.Literal("datatask.title.core.1796515200_system_tasks_follow_deal_owner"),
		Requires: []string{"core/1796372252"},
		Steps: []datatask.Step{{
			Name: "hand_tasks_to_deal_owners", Limit: 100, MinLimit: 5,
			Audit:    datatask.AuditPolicy{PerRecord: true},
			Estimate: CountDealsWithStrandedSystemTasks, Batch: repairStrandedSystemTasksBatch,
		}},
	}
}

// strandedSystemTasksDealSQL is a live deal whose owner differs from a previous
// owner who still holds one of its open system tasks.
func strandedSystemTasksDealSQL(arg func(any) int) string {
	return `d.owner_id IS NOT NULL AND d.archived_at IS NULL AND EXISTS (SELECT 1 FROM activity a WHERE ` +
		openDealSystemTasksSQL(arg, "d.id") + ` AND a.assignee_id IS DISTINCT FROM d.owner_id
		   AND a.assignee_id IN (` + previousOwnersSQL("d.id") + `))`
}

// CountDealsWithStrandedSystemTasks counts the deals the data task still has to visit.
func CountDealsWithStrandedSystemTasks(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, false, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	var count int64
	err := q.QueryRow(ctx, fmt.Sprintf(`SELECT count(*) FROM (SELECT d.id FROM deal d WHERE %s ORDER BY d.id LIMIT $%d) p`,
		strandedSystemTasksDealSQL(arg), arg(maximum+1)), args...).Scan(&count)
	if err != nil {
		return 0, false, fmt.Errorf("activities: counting deals with stranded system tasks: %w", err)
	}
	return min(count, maximum), count > maximum, nil
}

func repairStrandedSystemTasksBatch(ctx context.Context, tx pgx.Tx, in datatask.BatchIn) (datatask.BatchOut, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return datatask.BatchOut{}, err
	}
	after, err := datatask.UUIDCursor(in.Cursor)
	if err != nil {
		return datatask.BatchOut{}, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	rows, err := tx.Query(ctx, fmt.Sprintf(`SELECT d.id, d.owner_id FROM deal d WHERE d.id > $%d AND %s ORDER BY d.id LIMIT $%d`,
		arg(after), strandedSystemTasksDealSQL(arg), arg(in.Limit)), args...)
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("activities: paging deals with stranded system tasks: %w", err)
	}
	type dealOwner struct{ Deal, Owner ids.UUID }
	page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[dealOwner])
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("activities: reading deals with stranded system tasks: %w", err)
	}
	scanned := make([]ids.UUID, 0, len(page))
	changed := 0
	for _, d := range page {
		scanned = append(scanned, d.Deal)
		moved, err := RepairDealSystemTasksTx(ctx, tx, d.Deal, d.Owner)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		changed += moved
	}
	return datatask.AdvanceUUID(in, scanned, changed)
}
