// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The stored standing columns on deal, computed in compose as the owner's seat.
// They are derived state, so a write commits no audit_log or event_outbox row.
// Each fact the standing rests on is audited at its own writer. An event would
// feed the consumer that queues the recompute. The trg_deal_updated function
// keeps version and updated_at off these writes.

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// StoredStanding is one deal's stored standing row.
type StoredStanding struct {
	DealID ids.UUID
	// Document is the whole standing, with the evidence it cites.
	Document json.RawMessage
	// State, DueAt, DueHasTime and EventAt repeat what the document holds, so a
	// read can order and filter without opening it.
	State      string
	DueAt      *time.Time
	DueHasTime *bool
	EventAt    *time.Time
	// Version is the rule version that wrote the document.
	Version    int
	ComputedAt time.Time
}

// StandingTarget is what a recompute needs to know about a deal before it runs.
type StandingTarget struct {
	DealID  ids.UUID
	OwnerID *ids.UUID
	// Live says the deal is open and not archived. Only a live deal has a standing.
	Live bool
}

// SetStandingTx stores a standing, and reports whether the row changed. A
// document equal to the stored one writes nothing. An archived deal is left
// as it is.
func (s *Store) SetStandingTx(ctx context.Context, tx pgx.Tx, standing StoredStanding) (bool, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE deal SET standing = $2::jsonb, standing_state = $3, standing_due_at = $4,
			standing_due_has_time = $5, standing_event_at = $6, standing_version = $7, standing_computed_at = $8
		WHERE id = $1 AND archived_at IS NULL
		  AND (standing IS DISTINCT FROM $2::jsonb OR standing_version IS DISTINCT FROM $7)`,
		standing.DealID, string(standing.Document), standing.State, standing.DueAt, standing.DueHasTime,
		standing.EventAt, standing.Version, standing.ComputedAt)
	if err != nil {
		return false, fmt.Errorf("store a deal's standing: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// ClearStandingTx removes the stored standing of a deal that is no longer open.
func (s *Store) ClearStandingTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `UPDATE deal SET standing = NULL, standing_state = NULL, standing_due_at = NULL,
			standing_due_has_time = NULL, standing_event_at = NULL, standing_version = NULL, standing_computed_at = NULL
		WHERE id = ANY($1) AND standing IS NOT NULL`, dealIDs)
	if err != nil {
		return 0, fmt.Errorf("clear a closed deal's standing: %w", err)
	}
	return int(tag.RowsAffected()), nil
}

// ReadStandingsTx returns the stored standing of each readable deal that has
// one. A deal the caller may not read, and one with no standing, are absent.
func (s *Store) ReadStandingsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (map[ids.UUID]StoredStanding, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, err
	}
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	where := fmt.Sprintf("d.id = ANY($%d) AND d.archived_at IS NULL AND d.standing IS NOT NULL", arg(dealIDs))
	scope, err := auth.ScopeClauseFor(ctx, dealTable, "d", arg)
	if err != nil {
		return nil, err
	}
	if scope != "" {
		where += " AND (" + scope + ")"
	}
	rows, err := tx.Query(ctx, `SELECT d.id, d.standing, d.standing_state, d.standing_due_at, d.standing_due_has_time,
			d.standing_event_at, d.standing_version, d.standing_computed_at
		FROM deal d WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("read stored standings: %w", err)
	}
	defer rows.Close()
	out := map[ids.UUID]StoredStanding{}
	for rows.Next() {
		var row StoredStanding
		if err := rows.Scan(&row.DealID, &row.Document, &row.State, &row.DueAt, &row.DueHasTime,
			&row.EventAt, &row.Version, &row.ComputedAt); err != nil {
			return nil, err
		}
		out[row.DealID] = row
	}
	return out, rows.Err()
}

// StandingTargetsTx reads the owner and liveness of deals, for the pass that
// recomputes them. It is the system's read and applies no row scope.
func (s *Store) StandingTargetsTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) ([]StandingTarget, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id, owner_id, status = 'open' AND archived_at IS NULL
		FROM deal WHERE id = ANY($1) ORDER BY id`, dealIDs)
	if err != nil {
		return nil, fmt.Errorf("read the deals to recompute: %w", err)
	}
	defer rows.Close()
	var out []StandingTarget
	for rows.Next() {
		var target StandingTarget
		if err := rows.Scan(&target.DealID, &target.OwnerID, &target.Live); err != nil {
			return nil, err
		}
		out = append(out, target)
	}
	return out, rows.Err()
}

// OpenDealsToStandTx pages the open deals in id order. With missingOnly it
// lists those with no standing at the given rule version.
func (s *Store) OpenDealsToStandTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, missingOnly bool, version int) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM deal
		WHERE status = 'open' AND archived_at IS NULL AND owner_id IS NOT NULL AND id > $1
		  AND (NOT $2 OR standing_version IS DISTINCT FROM $3)
		ORDER BY id LIMIT $4`, after, missingOnly, version, limit)
	if err != nil {
		return nil, fmt.Errorf("list the open deals to recompute: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}
