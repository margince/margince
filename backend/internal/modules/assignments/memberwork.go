// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assignments

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	assignmentsapi "github.com/margince/margince/backend/internal/contracts/assignments"
	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/workforce"
)

// InspectMemberAssignmentsTx returns no record details outside the caller's scope.
func InspectMemberAssignmentsTx(ctx context.Context, tx pgx.Tx, member ids.UUID, receiver *principal.Principal) (workforce.MemberWorkSnapshot, error) {
	snapshot, err := memberAssignmentSummaryTx(ctx, tx, member)
	if err != nil {
		return snapshot, err
	}
	rows, err := memberAssignmentsTx(ctx, tx, member)
	if err != nil {
		return snapshot, err
	}
	for _, row := range rows {
		live, err := assignmentParentLive(ctx, tx, row)
		if err != nil {
			return snapshot, err
		}
		if !live {
			continue
		}
		err = ensureParentReadable(ctx, tx, row.RecordType, row.RecordID, true)
		if err == nil {
			snapshot.Visible++
		} else if !assignmentTransferRefused(err) {
			return snapshot, err
		}
		if receiver == nil {
			continue
		}
		refusal, err := assignmentRefusal(ctx, tx, row, *receiver)
		if err != nil {
			return snapshot, err
		}
		if refusal == "" {
			snapshot.Transferable++
		}
	}
	return snapshot, nil
}

func memberAssignmentsTx(ctx context.Context, tx pgx.Tx, member ids.UUID) ([]assignmentRow, error) {
	if err := auth.Require(ctx, "user_admin", principal.ActionUpdate); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM record_assignment WHERE user_id=@member AND archived_at IS NULL AND source IS DISTINCT FROM @automatic ORDER BY id`, memberArguments(member))
	if err != nil {
		return nil, err
	}
	candidates, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, err
	}
	visible := []assignmentRow{}
	for _, id := range candidates {
		row, err := readAssignmentRow(ctx, tx, id)
		if assignmentTransferRefused(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		visible = append(visible, row)
	}
	return visible, nil
}

const memberTransferArgument = "member"

const memberAssignmentParents = ` FROM record_assignment a
 LEFT JOIN company c ON c.id=a.company_id
 LEFT JOIN deal d ON d.id=a.deal_id
 LEFT JOIN project p ON p.id=a.project_id
 WHERE a.user_id=@member AND a.archived_at IS NULL`

// personalAssignments leaves out the responsibilities Margince added itself.
const personalAssignments = ` AND a.source IS DISTINCT FROM @automatic`

func memberArguments(member ids.UUID) pgx.StrictNamedArgs {
	return pgx.StrictNamedArgs{memberTransferArgument: member, "automatic": AutomaticSource}
}

func memberAssignmentSummaryTx(ctx context.Context, tx pgx.Tx, member ids.UUID) (workforce.MemberWorkSnapshot, error) {
	var snapshot workforce.MemberWorkSnapshot
	if err := auth.Require(ctx, "user_admin", principal.ActionUpdate); err != nil {
		return snapshot, err
	}
	var stamp string
	err := tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE COALESCE(c.archived_at,d.archived_at,p.archived_at) IS NULL),
 COALESCE(string_agg(a.id::text || ':' || a.version::text || ':' || COALESCE(c.version,d.version,p.version)::text || ':' ||
 (COALESCE(c.archived_at,d.archived_at,p.archived_at) IS NULL)::text,';' ORDER BY a.id),'')`+memberAssignmentParents+personalAssignments, memberArguments(member)).Scan(&snapshot.Owned, &stamp)
	snapshot.Stamp = []string{"record_assignment:" + stamp}
	return snapshot, err
}

func assignmentParentLive(ctx context.Context, tx pgx.Tx, row assignmentRow) (bool, error) {
	if _, err := parentColumn(row.RecordType); err != nil {
		return false, err
	}
	query := fmt.Sprintf("SELECT archived_at IS NULL FROM %s WHERE id=@id", pgx.Identifier{string(row.RecordType)}.Sanitize())
	var live bool
	err := tx.QueryRow(ctx, query, pgx.StrictNamedArgs{"id": row.RecordID}).Scan(&live)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return live, err
}

// assignmentRefusal names the first check that stops row moving to receiver,
// or "" when it can move.
func assignmentRefusal(ctx context.Context, tx pgx.Tx, row assignmentRow, receiver principal.Principal) (identityapi.UserHandoverStayedReason, error) {
	if receiver.Type != principal.PrincipalHuman {
		return identityapi.UserHandoverStayedReasonOther, nil
	}
	if err := readAssignableRole(ctx, tx, row.RoleID, row.RecordType, assignmentsapi.AssignmentSubjectKindUser, false); err != nil {
		if assignmentTransferRefused(err) {
			return identityapi.UserHandoverStayedReasonRoleUnavailable, nil
		}
		return "", err
	}
	allowed, err := auth.WritableLiveBy(ctx, tx, string(row.RecordType), row.RecordID)
	if err != nil {
		return "", err
	}
	if !allowed {
		return identityapi.UserHandoverStayedReasonCallerCannotEdit, nil
	}
	allowed, err = auth.WritableLiveBy(principal.WithActor(ctx, receiver), tx, string(row.RecordType), row.RecordID)
	if err != nil || allowed {
		return "", err
	}
	return identityapi.UserHandoverStayedReasonReceiverCannotEdit, nil
}

// ArchiveRetiredMemberAssignmentsTx ends stale responsibilities without changing a retired parent.
func ArchiveRetiredMemberAssignmentsTx(ctx context.Context, tx pgx.Tx, member ids.UUID) error {
	if err := auth.Require(ctx, "user_admin", principal.ActionUpdate); err != nil {
		return err
	}
	for _, kind := range []assignmentsapi.AssignmentRecordType{assignmentsapi.AssignmentRecordTypeCompany, assignmentsapi.AssignmentRecordTypeDeal, assignmentsapi.AssignmentRecordTypeProject} {
		column, err := parentColumn(kind)
		if err != nil {
			return err
		}
		query := fmt.Sprintf(`SELECT 1 FROM %s p JOIN record_assignment a ON a.%s=p.id
   WHERE a.user_id=@member AND a.archived_at IS NULL ORDER BY p.id FOR UPDATE OF p`, pgx.Identifier{string(kind)}.Sanitize(), pgx.Identifier{column}.Sanitize())
		if _, err := tx.Exec(ctx, query, pgx.StrictNamedArgs{memberTransferArgument: member}); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `SELECT a.id,a.version`+memberAssignmentParents+` AND COALESCE(c.archived_at,d.archived_at,p.archived_at) IS NOT NULL ORDER BY a.id FOR UPDATE OF a`, pgx.StrictNamedArgs{memberTransferArgument: member})
	if err != nil {
		return err
	}
	type ended struct {
		ID      ids.UUID
		Version int64
	}
	endedRows, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ended])
	if err != nil {
		return err
	}
	for _, row := range endedRows {
		if err := archiveAssignmentTx(ctx, tx, assignmentRow{ID: row.ID, Version: row.Version}, map[string]any{"ended_with_parent": true}); err != nil {
			return err
		}
	}
	return nil
}

// EndAutomaticMemberAssignmentsTx ends the responsibilities Margince added by
// itself once the member has left. An active member keeps them.
func EndAutomaticMemberAssignmentsTx(ctx context.Context, tx pgx.Tx, member ids.UUID) error {
	if err := auth.Require(ctx, "user_admin", principal.ActionUpdate); err != nil {
		return err
	}
	var departed bool
	err := tx.QueryRow(ctx, `SELECT status='deactivated' OR archived_at IS NOT NULL FROM app_user WHERE id=@member`,
		pgx.StrictNamedArgs{memberTransferArgument: member}).Scan(&departed)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !departed {
		return nil
	}
	if err != nil {
		return err
	}
	return endAutomaticAssignmentsTx(ctx, tx, member)
}

// EndAutomaticMemberAssignmentsOnRemovalTx ends them for a member being removed or merged away.
func EndAutomaticMemberAssignmentsOnRemovalTx(ctx context.Context, tx pgx.Tx, member ids.UUID) error {
	if err := auth.Require(ctx, "user_admin", principal.ActionUpdate); err != nil {
		return err
	}
	return endAutomaticAssignmentsTx(ctx, tx, member)
}

func endAutomaticAssignmentsTx(ctx context.Context, tx pgx.Tx, member ids.UUID) error {
	rows, err := tx.Query(ctx, `SELECT id,version FROM record_assignment
		WHERE user_id=@member AND archived_at IS NULL AND source=@automatic ORDER BY id FOR UPDATE`, memberArguments(member))
	if err != nil {
		return err
	}
	type label struct {
		ID      ids.UUID
		Version int64
	}
	labels, err := pgx.CollectRows(rows, pgx.RowToStructByPos[label])
	if err != nil {
		return err
	}
	for _, l := range labels {
		if err := archiveAssignmentTx(ctx, tx, assignmentRow{ID: l.ID, Version: l.Version}, map[string]any{"ended_with_member": true}); err != nil {
			return err
		}
	}
	return nil
}
