// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

const (
	repairAfterArg              = "after"
	automaticTaskRepairEvidence = "automatic_task_repair"
)

func duplicateLeadTaskSQL(alias string) string {
	return `EXISTS(SELECT 1 FROM activity_link original
 JOIN activity_link next_link ON next_link.lead_id=original.lead_id
 JOIN activity newest ON newest.id=next_link.activity_id
 WHERE original.activity_id=` + alias + `.id AND newest.kind='task' AND NOT newest.is_done AND newest.archived_at IS NULL
 AND ` + storekit.LeadTaskCanReplaceSQL("newest") + `
 AND newest.source_system=` + alias + `.source_system AND (newest.created_at,newest.id)>(` + alias + `.created_at,` + alias + `.id))`
}

// LeadTaskRepair limits retirement to a known reason and an untouched task.
type LeadTaskRepair uint8

// Each repair uses the same safeguards against retiring work a seller adopted.
const (
	DuplicateLeadTask LeadTaskRepair = iota
	NoticeLeadTask
)

func (r LeadTaskRepair) eligibleSQL() string {
	var reason string
	switch r {
	case DuplicateLeadTask:
		reason = duplicateLeadTaskSQL("t")
	case NoticeLeadTask:
		reason = storekit.LeadNoticeTaskSQL("t")
	default:
		return scopeNothing
	}
	return "t.source_system=@source AND " + pristineRepairTaskSQL("t") + " AND " + reason
}

// RetireTx locks leads before rechecking eligibility to match the task writer.
func (r LeadTaskRepair) RetireTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, now time.Time) ([]ids.UUID, int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, 0, err
	}
	rows, err := tx.Query(ctx, `SELECT t.id FROM activity t WHERE t.restricted_at IS NULL AND t.id>@after AND `+r.eligibleSQL()+` ORDER BY t.id LIMIT @limit`, pgx.NamedArgs{ledgerSourceKey: provenance.LeadRepliedSource, repairAfterArg: after, argLimit: limit})
	if err != nil {
		return nil, 0, fmt.Errorf("activities: reading qualification tasks: %w", err)
	}
	scanned, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, 0, err
	}
	// The writer locks the lead before its task; repair takes those locks in the same order.
	if _, err := tx.Exec(ctx, `SELECT id FROM lead WHERE id IN (SELECT lead_id FROM activity_link WHERE activity_id=ANY(@tasks)) ORDER BY id FOR UPDATE`, pgx.NamedArgs{"tasks": scanned}); err != nil {
		return nil, 0, err
	}
	retired := 0
	for _, id := range scanned {
		var eligible bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM activity t WHERE t.restricted_at IS NULL AND t.id=@id AND `+r.eligibleSQL()+`)`, pgx.NamedArgs{"id": id, ledgerSourceKey: provenance.LeadRepliedSource}).Scan(&eligible); err != nil {
			return nil, 0, err
		}
		if !eligible {
			continue
		}
		if _, err := archiveActivityInTx(ctx, tx, ids.From[ids.ActivityKind](id), nil, archiveOptions{pristineTask: true}, now); err != nil {
			if errors.Is(err, apperrors.ErrConflict) || errors.Is(err, apperrors.ErrNotFound) {
				continue
			}
			return nil, 0, fmt.Errorf("activities: retiring qualification task: %w", err)
		}
		retired++
	}
	return scanned, retired, nil
}

// Count caps the estimate at the operator's requested ceiling.
func (r LeadTaskRepair) Count(ctx context.Context, q datatask.Querier, maximum int64) (int64, bool, error) {
	var count int64
	err := q.QueryRow(ctx, `SELECT count(*) FROM (SELECT t.id FROM activity t WHERE t.restricted_at IS NULL AND `+r.eligibleSQL()+` LIMIT @limit) candidates`, pgx.NamedArgs{ledgerSourceKey: provenance.LeadRepliedSource, argLimit: maximum + 1}).Scan(&count)
	return min(count, maximum), count > maximum, err
}
