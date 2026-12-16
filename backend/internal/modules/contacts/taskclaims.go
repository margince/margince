// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TaskClaim retains recipient identity independently of task completion.
type TaskClaim struct {
	ClaimOnTask
	Task        *ids.UUID
	Locator     string
	DisplayName string
	Status      string
}

// ClaimsOnTasks applies both task and contact visibility before returning recipients.
func (s *Store) ClaimsOnTasks(ctx context.Context, tasks []ids.UUID) ([]TaskClaim, error) {
	return s.readTaskClaims(ctx, tasks, "c.task_activity_id")
}

// ClaimsByIDs preserves the same visibility rules when a proposal names recipients.
func (s *Store) ClaimsByIDs(ctx context.Context, claims []ids.UUID) ([]TaskClaim, error) {
	return s.readTaskClaims(ctx, claims, "c.id")
}

func (s *Store) readTaskClaims(ctx context.Context, named []ids.UUID, identity string) ([]TaskClaim, error) {
	query, args, err := taskClaimsStatement(ctx, named, identity)
	if err != nil || len(named) == 0 {
		return nil, err
	}
	var out []TaskClaim
	err = s.tx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return fmt.Errorf("read task recipient claims: %w", err)
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TaskClaim, error) {
			var claim TaskClaim
			err := row.Scan(&claim.ID, &claim.Contact, &claim.Source, &claim.Task, &claim.DisplayName, &claim.Status, &claim.Locator)
			return claim, err
		})
		if err != nil {
			return fmt.Errorf("read task recipient claims: %w", err)
		}
		out, err = claimsWithReadableActivities(ctx, tx, out)
		return err
	})
	return out, err
}

// claimsWithReadableActivities keeps the claims whose source, and whose task if
// they have one, are live activities the reader may open.
func claimsWithReadableActivities(ctx context.Context, tx pgx.Tx, claims []TaskClaim) ([]TaskClaim, error) {
	named := make([]ids.UUID, 0, 2*len(claims))
	for _, claim := range claims {
		named = append(named, claim.Source)
		if claim.Task != nil {
			named = append(named, *claim.Task)
		}
	}
	readable, err := auth.ActivityContentSubset(ctx, tx, named, true)
	if err != nil {
		return nil, fmt.Errorf("read task recipient claims: %w", err)
	}
	return slices.DeleteFunc(claims, func(claim TaskClaim) bool {
		return !readable[claim.Source] || claim.Task != nil && !readable[*claim.Task]
	}), nil
}

// taskClaimsStatement reads the claims whose identity column holds one of the
// named ids, inside the reader's contact scope. Whether the reader may open
// their activities is claimsWithReadableActivities' to answer.
func taskClaimsStatement(ctx context.Context, named []ids.UUID, identity string) (string, []any, error) {
	if err := auth.Require(ctx, "contact", principal.ActionRead); err != nil {
		return "", nil, err
	}
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return "", nil, err
	}
	if len(named) == 0 {
		return "", nil, nil
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	taskPos := arg(named)
	scope, err := auth.ScopeClauseFor(ctx, "contact", "pr", arg)
	if err != nil {
		return "", nil, err
	}
	if scope == "" {
		scope = sqlAlwaysVisible
	}
	renewal, err := auth.CommitmentEvidenceClause(ctx, "c.source_activity_id", "c.evidence_fingerprint", arg)
	if err != nil {
		return "", nil, err
	}
	return fmt.Sprintf(`
 SELECT c.id, c.contact_id, c.source_activity_id, c.task_activity_id, pr.full_name, c.status, c.evidence_fingerprint
 FROM conversation_claim c
 JOIN contact pr ON pr.id = c.contact_id AND pr.archived_at IS NULL
 JOIN activity a ON a.id = c.source_activity_id AND a.archived_at IS NULL
 WHERE %s = ANY($%d) AND (%s) AND (%s)
 ORDER BY c.task_activity_id, pr.full_name, c.id`, identity, taskPos, scope, renewal), args, nil
}
