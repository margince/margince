// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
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

// RepairDealSystemTasksTx moves every open system task a previous owner of the
// deal still holds to the deal's current owner. It reads that owner itself
// under a lock on the deal. This is the move FollowDealSystemTasksTx makes,
// found from the audit history, for an owner change that did not move them.
// A task a colleague ever assigned stays.
func RepairDealSystemTasksTx(ctx context.Context, tx pgx.Tx, dealID ids.UUID) (int, error) {
	var owner *ids.UserID
	err := tx.QueryRow(ctx, `SELECT owner_id FROM deal WHERE id = $1 AND archived_at IS NULL FOR SHARE`, dealID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner == nil) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("activities: reading the deal's owner: %w", err)
	}
	return moveDealSystemTasks(ctx, tx, dealID, *owner, func(arg func(any) int) string {
		return "a.assignee_id IN (" + previousOwnersSQL(fmt.Sprintf("$%d", arg(dealID))) + ") AND " + neverAssignedByAMemberSQL
	})
}

// RepairDealSystemTasks is RepairDealSystemTasksTx in a transaction of its own.
func (s *Store) RepairDealSystemTasks(ctx context.Context, dealID ids.UUID) (int, error) {
	moved := 0
	err := s.tx(ctx, func(tx pgx.Tx) error {
		var err error
		moved, err = RepairDealSystemTasksTx(ctx, tx, dealID)
		return err
	})
	return moved, err
}

// neverAssignedByAMemberSQL holds a task whose assignee only the system has
// set, so a colleague a member chose is not taken for a stranded holder.
const neverAssignedByAMemberSQL = `NOT EXISTS (SELECT 1 FROM audit_log t
	 WHERE t.entity_type = 'activity' AND t.entity_id = a.id AND t.actor_type <> 'system' AND t.after ? 'assignee_id')`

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
		deal, arg(string(commonapi.ActivityKindTask)), systemWorkSQL("a", fmt.Sprintf("$%d", arg(dealFollowSources()))),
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
	open := openDealSystemTasksSQL(arg, fmt.Sprintf("$%d", arg(dealID)))
	notOwner, held := arg(owner), holder(arg)
	query := fmt.Sprintf(`
		SELECT a.id FROM activity a
		 WHERE %s AND a.assignee_id IS DISTINCT FROM $%d AND %s
		 ORDER BY a.id FOR UPDATE OF a`, open, notOwner, held)
	rows, err := tx.Query(ctx, query, args...)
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

// strandedSystemTasksDealSQL is a live deal whose owner can hold work and whose
// open system task a previous owner still holds. An owner who cannot hold work
// leaves the deal out of scope, as the live hand-over leaves its tasks.
func strandedSystemTasksDealSQL(arg func(any) int) string {
	return `d.owner_id IS NOT NULL AND d.archived_at IS NULL AND EXISTS (SELECT 1 FROM (
		   SELECT id AS owner_id, status, archived_at, is_agent, seat_type FROM app_user
		    WHERE id = d.owner_id AND removed_at IS NULL) u WHERE ` + auth.AssigneeEligibleSQL("u") + `)
		 AND EXISTS (SELECT 1 FROM activity a WHERE ` +
		openDealSystemTasksSQL(arg, "d.id") + ` AND a.assignee_id IS DISTINCT FROM d.owner_id
		   AND a.assignee_id IN (` + previousOwnersSQL("d.id") + `) AND ` + neverAssignedByAMemberSQL + `)`
}

// CountDealsWithStrandedSystemTasks counts the deals the data task still has to visit.
func CountDealsWithStrandedSystemTasks(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	if err := auth.Require(ctx, "data_task", principal.ActionRead); err != nil {
		return 0, false, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	var count int64
	scope := strandedSystemTasksDealSQL(arg)
	query := fmt.Sprintf(`SELECT count(*) FROM (SELECT d.id FROM deal d WHERE %s ORDER BY d.id LIMIT $%d) p`, scope, arg(maximum+1))
	err := q.QueryRow(ctx, query, args...).Scan(&count)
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
	afterAt := arg(after)
	scope := strandedSystemTasksDealSQL(arg)
	query := fmt.Sprintf(`SELECT d.id FROM deal d WHERE d.id > $%d AND %s ORDER BY d.id LIMIT $%d`, afterAt, scope, arg(in.Limit))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("activities: paging deals with stranded system tasks: %w", err)
	}
	page, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return datatask.BatchOut{}, fmt.Errorf("activities: reading deals with stranded system tasks: %w", err)
	}
	changed := 0
	for _, deal := range page {
		moved, err := RepairDealSystemTasksTx(ctx, tx, deal)
		if err != nil {
			return datatask.BatchOut{}, err
		}
		changed += moved
	}
	return datatask.AdvanceUUID(in, page, changed)
}
