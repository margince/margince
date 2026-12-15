// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package aiactivity

// The AI-work-health read: the caller's own runs that went wrong — failed
// inside a bounded window, or live past the lease their source declared. It
// reads the same projection Mine reads and claims only AI work: email
// delivery, capture backfills and scheduled sends never reach ai_task_run,
// and a lane fed from here must not present itself as general job health.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TroubledRun is one of the caller's runs that went wrong: State is "failed"
// or the read-time StateStalled, and OccurredAt is when it failed or, for a
// stalled run, when it started.
type TroubledRun struct {
	ID ids.UUID
	// Kind is which task ran. It is what two failures of one broken task have
	// in common, and what tells them from a different task that also failed.
	Kind         string
	State        string
	OccurredAt   time.Time
	Summary      *string
	SubjectLabel *string
}

// troubledSQL reads both failure shapes in ONE statement, for the same
// snapshot reason feedSQL does. The stalled arm decides staleness in SQL
// against the database clock, exactly as the live arm of feedSQL does; the
// failed arm bounds on finished_at because "what failed recently" is a
// question about when it failed.
//
// The outer SELECT is what makes the lane's bound and its order real: each
// arm's LIMIT only prefilters, the outer LIMIT caps the LANE at the page the
// contract promises, and UNION ALL alone guarantees no order — the outer
// ORDER BY is what puts stalled work first, newest within each shape.
const troubledSQL = `
SELECT id, kind, state, occurred_at, summary, subject_label FROM (
  (
    SELECT id, kind, '` + StateStalled + `' AS state,
           COALESCE(started_at, queued_at) AS occurred_at,
           left(summary, $4) AS summary, left(subject_label, $5) AS subject_label
      FROM ai_task_run
     WHERE actor_user_id = $1
       AND state IN ('queued','running')
       AND ` + pastLeaseSQL + `
     ORDER BY COALESCE(started_at, queued_at) DESC, id DESC
     LIMIT $3
  )
  UNION ALL
  (
    SELECT id, kind, state,
           COALESCE(finished_at, started_at, queued_at) AS occurred_at,
           left(summary, $4) AS summary, left(subject_label, $5) AS subject_label
      FROM ai_task_run
     WHERE actor_user_id = $1
       AND state = 'failed'
       AND finished_at >= $2
     ORDER BY finished_at DESC, id DESC
     LIMIT $3
  )
) troubled
ORDER BY (state = '` + StateStalled + `') DESC, occurred_at DESC, id DESC
LIMIT $3`

// othersTroubledSQL is troubledSQL for every run but the caller's.
var othersTroubledSQL = strings.ReplaceAll(troubledSQL, "actor_user_id = $1", "actor_user_id IS DISTINCT FROM $1")

// OthersTroubled answers the failed and stalled runs of everyone but the caller,
// by the same read as Troubled. Only a reader of job health may ask. A
// colleague's run comes back without its summary and subject label, because
// both can name a record the reader may not see.
func (s *Store) OthersTroubled(ctx context.Context, since time.Time, limit int) ([]TroubledRun, error) {
	if err := auth.Require(ctx, "job_health", principal.ActionRead); err != nil {
		return nil, err
	}
	me, err := personalReader(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := s.troubledBy(ctx, othersTroubledSQL, me, since, limit)
	for i := range runs {
		runs[i].Summary, runs[i].SubjectLabel = nil, nil
	}
	return runs, err
}

// Troubled answers the calling contact's own failed and stalled runs — failed
// since `since`, stalled right now — bounded by limit, stalled first and
// newest within each shape. The contact comes from the bound principal and is
// not a parameter, for the reason Mine's doc states; a caller with no contact
// behind it is refused with the permission sentinel, which the attention feed
// renders as a withheld lane rather than a broken day.
func (s *Store) Troubled(ctx context.Context, since time.Time, limit int) ([]TroubledRun, error) {
	contact, err := personalReader(ctx)
	if err != nil {
		return nil, err
	}
	return s.troubledBy(ctx, troubledSQL, contact, since, limit)
}

func (s *Store) troubledBy(ctx context.Context, query string, contact ids.UserID, since time.Time, limit int) ([]TroubledRun, error) {
	var troubled []TroubledRun
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		rows, txErr := tx.Query(ctx, query,
			contact, since, limit, SummaryBound, SubjectLabelBound)
		if txErr != nil {
			return txErr
		}
		defer rows.Close()
		troubled = []TroubledRun{}
		for rows.Next() {
			var run TroubledRun
			if scanErr := rows.Scan(&run.ID, &run.Kind, &run.State,
				&run.OccurredAt, &run.Summary, &run.SubjectLabel); scanErr != nil {
				return scanErr
			}
			troubled = append(troubled, run)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("aiactivity: %w", err)
	}
	return troubled, nil
}

// personalReader is the guard Mine and Troubled share: the contact comes from
// the bound principal or the read is refused with the permission sentinel —
// never a parameter, so another seat's feed cannot be expressed.
func personalReader(ctx context.Context) (ids.UserID, error) {
	actor, ok := principal.Actor(ctx)
	if !ok || actor.UserID.IsZero() {
		return ids.UserID{}, fmt.Errorf("a personal read needs an authenticated contact: %w", apperrors.ErrPermissionDenied)
	}
	return ids.From[ids.UserKind](actor.UserID), nil
}
