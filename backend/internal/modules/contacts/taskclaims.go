// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

// TaskClaim retains recipient identity independently of task completion.
type TaskClaim struct {
	ClaimOnTask
	Task        *ids.UUID
	Locator     string
	DisplayName string
	Status      string
	// Chased marks a customer's promise that the follow-up Task chases. It is
	// not that task's claim: finishing the follow-up leaves the promise open.
	Chased bool
}

// claimKey is how a read finds its claims: the column the ids match, the
// task each claim answers to, and the join it needs.
type claimKey struct {
	match, task, join string
	chased            bool
}

// claimTaskColumn is the task a claim stands for.
const claimTaskColumn = "c.task_activity_id"

var (
	claimsOnTask = claimKey{match: claimTaskColumn, task: claimTaskColumn}
	claimsByID   = claimKey{match: "c.id", task: claimTaskColumn}
	// A follow-up task carries the promise's own locator and source.
	claimsChased = claimKey{match: "f.id", task: "f.id", chased: true, join: `
 JOIN activity f ON f.source_activity_id = c.source_activity_id AND f.source_id = c.evidence_fingerprint
  AND f.source_system = '` + provenance.CommitmentTaskSource + `' AND f.kind = 'task' AND f.archived_at IS NULL
  AND c.kind = 'commitment_theirs' AND c.task_activity_id IS NULL`}
)

// ClaimsOnTasks applies both task and contact visibility before returning recipients.
func (s *Store) ClaimsOnTasks(ctx context.Context, tasks []ids.UUID) ([]TaskClaim, error) {
	return s.readTaskClaims(ctx, tasks, claimsOnTask)
}

// ClaimsByIDs preserves the same visibility rules when a proposal names recipients.
func (s *Store) ClaimsByIDs(ctx context.Context, claims []ids.UUID) ([]TaskClaim, error) {
	return s.readTaskClaims(ctx, claims, claimsByID)
}

// ClaimsOnOrChasedByTasks also reads, in the same statement, the customer
// promises the named follow-up tasks chase, marked Chased.
func (s *Store) ClaimsOnOrChasedByTasks(ctx context.Context, tasks []ids.UUID) ([]TaskClaim, error) {
	return s.readTaskClaims(ctx, tasks, claimsOnTask, claimsChased)
}

func (s *Store) readTaskClaims(ctx context.Context, named []ids.UUID, keys ...claimKey) ([]TaskClaim, error) {
	query, args, err := taskClaimsStatement(ctx, named, keys...)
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
			err := row.Scan(&claim.ID, &claim.Contact, &claim.Source, &claim.Task, &claim.DisplayName, &claim.Status, &claim.Locator, &claim.Chased)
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

// taskClaimsStatement reads the claims whose key column holds one of the
// named ids, inside the reader's contact scope, one branch per key. Whether
// the reader may open their activities is claimsWithReadableActivities' to answer.
func taskClaimsStatement(ctx context.Context, named []ids.UUID, keys ...claimKey) (string, []any, error) {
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
	branches := make([]string, len(keys))
	for i, key := range keys {
		branches[i] = fmt.Sprintf(`
 SELECT c.id, c.contact_id, c.source_activity_id, %[1]s AS task_id, pr.full_name, c.status, c.evidence_fingerprint, %[2]t AS chased
 FROM conversation_claim c
 JOIN contact pr ON pr.id = c.contact_id AND pr.archived_at IS NULL
 JOIN activity a ON a.id = c.source_activity_id AND a.archived_at IS NULL%[3]s
 WHERE %[4]s = ANY($%[5]d) AND (%[6]s) AND (%[7]s)`, key.task, key.chased, key.join, key.match, taskPos, scope, renewal)
	}
	return strings.Join(branches, "\n UNION ALL") + "\n ORDER BY task_id, full_name, id", args, nil
}
