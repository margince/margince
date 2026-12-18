// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// FollowUpPromise is one open task of the reader's derived from an email.
type FollowUpPromise struct {
	ID, Email ids.UUID
	Review    bool
	// DueAt is the instant the task lane orders by; nil when undated.
	DueAt *time.Time
}

// Only candidate IDs cross the cut. TasksIn rechecks the task, its
// evidence and the reader's scope before a reminder can join a row.
func followUpPromisesSQL(emails, reader string) string {
	return `WITH candidates AS (
 SELECT promise.id, promise.source_activity_id AS mail
 FROM activity promise
 WHERE promise.source_activity_id IS NOT NULL AND promise.source_activity_id = ANY (` + emails + `::uuid[])
 UNION ALL
 SELECT legacy.id, mail.id FROM unnest(` + emails + `::uuid[]) AS mail(id)
 JOIN activity_link filing ON filing.activity_id=mail.id AND filing.deal_id IS NOT NULL
 JOIN activity_link task_link ON task_link.deal_id=filing.deal_id
 JOIN activity legacy ON legacy.id=task_link.activity_id AND legacy.source_activity_id IS NULL
 LEFT JOIN approval p ON p.target_entity_id=filing.deal_id AND p.id::text=legacy.source_id
 WHERE legacy.source_system='` + provenance.OvernightReconcileSource + `'
 AND (legacy.source_id=filing.deal_id::text || '/' || mail.id::text
 OR p.proposed_change->>'evidence_activity_id'=mail.id::text))
 SELECT promise.id, candidates.mail, ` + storekit.TaskDueSQL("promise") + `, ` + overnightReviewSQL("promise") + `
 FROM candidates JOIN activity promise ON promise.id=candidates.id
 WHERE promise.kind='task' AND NOT promise.is_done AND ` + readersFollowUpSQL("promise", reader)
}

// FollowUpPromises names the reader's own open tasks derived from any of these
// emails. It answers ids and due dates only: a caller draws a task through the
// task lane's own read, which holds the Worklist's rules for it.
func (s *Store) FollowUpPromises(ctx context.Context, emails []ids.UUID) ([]FollowUpPromise, error) {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return nil, err
	}
	reader := readerOrNobody(ctx)
	if reader.IsZero() || len(emails) == 0 {
		return nil, nil
	}
	var out []FollowUpPromise
	err := s.tx(ctx, func(tx pgx.Tx) error {
		args := []any{}
		arg := func(v any) string { args = append(args, v); return sprintf("$%d", len(args)) }
		query := followUpPromisesSQL(arg(emails), arg(reader))
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (FollowUpPromise, error) {
			var promise FollowUpPromise
			err := row.Scan(&promise.ID, &promise.Email, &promise.DueAt, &promise.Review)
			return promise, err
		})
		return err
	})
	return out, err
}

// promiseKeptSQL is true when the reader completed a task derived from the
// mail on alias a and has none of them open. The task stood for the follow-up
// on the worklist, so completing it completes the reminder too.
func promiseKeptSQL(reader string) string {
	derived := `SELECT 1 FROM activity promise
	    WHERE promise.source_activity_id = a.id AND promise.kind = 'task' AND ` + readersPromiseSQL("promise", reader)
	return `(EXISTS (` + derived + ` AND promise.is_done) AND NOT EXISTS (` + derived + ` AND NOT promise.is_done))`
}

// readersPromiseSQL limits settlement to promises held by this reader.
func readersPromiseSQL(alias, reader string) string {
	// Reviews cite evidence but do not promise delivery.
	return readersFollowUpSQL(alias, reader) +
		` AND NOT (` + overnightReviewSQL(alias) + `)`
}

func readersFollowUpSQL(alias, reader string) string {
	return alias + `.archived_at IS NULL AND ` + alias + `.assignee_id = ` + reader
}

func overnightReviewSQL(alias string) string {
	return alias + `.source_system IS NOT DISTINCT FROM '` + provenance.OvernightReconcileSource + `'`
}
