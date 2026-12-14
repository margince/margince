// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

// The stored standing columns on deal, computed in compose as the owner's seat.
// They are a derived reading, like owed_verdict on an activity.
// One audit row records a change of the stored document, and no event follows.
// The closed catalog has no verb for a derived reading.
// An event would feed cg:deal-standing, the consumer that queues the recompute.
// The trg_deal_updated function keeps version and updated_at off these writes.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/generatedsummary"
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
	// BoundaryAt is the earliest later instant at which a rule that reads the
	// clock would change the document. Nil when none would.
	BoundaryAt *time.Time
	// Advice is the sentence the model wrote for the reader, set only by
	// ReadStandingsTx. It is set only while it matches the evidence the
	// standing cites now. It may cite activities the reader cannot open. The
	// standing reader checks that.
	Advice *StoredAdvice
}

// StoredAdvice is the model's sentence for one deal and its owner.
type StoredAdvice struct {
	Text string
	// Seen lists the activities the model was shown, cited or not.
	Seen      []ids.UUID
	Language  string
	WrittenAt time.Time
}

// StandingTarget is what a recompute needs to know about a deal before it runs.
type StandingTarget struct {
	DealID  ids.UUID
	OwnerID *ids.UUID
	// Live says the deal is open and not archived. Only a live deal has a standing.
	Live bool
}

// SetStandingTx stores a standing, and reports the state it replaced and whether the stored document
// changed. A document equal to the stored one leaves the audit trail alone and
// only moves the boundary and the computed time. An archived deal is left as it
// is.
func (s *Store) SetStandingTx(ctx context.Context, tx pgx.Tx, standing StoredStanding) (bool, *string, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return false, nil, err
	}
	var (
		changed    bool
		priorState *string
	)
	err := tx.QueryRow(ctx, `WITH prior AS (
			SELECT id, standing, standing_state, standing_due_at, standing_version, standing_boundary_at
			  FROM deal WHERE id = $1 AND archived_at IS NULL FOR UPDATE
		), written AS (
			UPDATE deal d SET standing = $2::jsonb, standing_state = $3, standing_due_at = $4,
				standing_due_has_time = $5, standing_event_at = $6, standing_version = $7, standing_computed_at = $8,
				standing_boundary_at = $9
			FROM prior WHERE d.id = prior.id
			  AND (prior.standing IS DISTINCT FROM $2::jsonb OR prior.standing_version IS DISTINCT FROM $7
			       OR prior.standing_boundary_at IS DISTINCT FROM $9)
			RETURNING prior.standing IS DISTINCT FROM $2::jsonb OR prior.standing_version IS DISTINCT FROM $7,
				prior.standing_state
		) SELECT * FROM written`,
		standing.DealID, string(standing.Document), standing.State, standing.DueAt, standing.DueHasTime,
		standing.EventAt, standing.Version, standing.ComputedAt, standing.BoundaryAt).
		Scan(&changed, &priorState)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, fmt.Errorf("store a deal's standing: %w", err)
	}
	if !changed {
		return false, nil, nil
	}
	// The row names the change in its evidence and carries no image.
	// The History tab prints images, so it does not list this as an edit.
	if _, err := storekit.AuditEventWithEvidence(ctx, tx, "update", "deal", standing.DealID, nil, map[string]any{
		"standing_state_before": priorState, "standing_state": standing.State,
		"standing_version": standing.Version, "standing_due_at": standing.DueAt,
	}); err != nil {
		return false, nil, err
	}
	return true, priorState, nil
}

// ClearStandingTx removes the stored standing of deals that no longer have one
// to show, and records the change on each that held one.
func (s *Store) ClearStandingTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) (int, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return 0, err
	}
	cleared, err := generatedsummary.ForgetStandings(ctx, tx, generatedsummary.StandingScope{Deals: dealIDs})
	if err != nil {
		return 0, err
	}
	if len(cleared) == 0 {
		return 0, nil
	}
	for _, id := range cleared {
		if _, err := storekit.AuditEventWithEvidence(ctx, tx, "update", "deal", id, nil,
			map[string]any{"standing_cleared": true}); err != nil {
			return 0, err
		}
	}
	return len(cleared), nil
}

// ReadStandingsTx returns the stored standing of each readable deal that has
// one. A deal the caller may not read, and one with no standing, are absent.
//
// The document it returns was computed as the deal's owner and cites records
// the caller may not read. Only compose/dealstatus's StoredStandings.ReadAsTx
// calls it, and it admits each cited record under the actual reader.
// TestOnlyTheStandingReaderOpensTheStoredDocument holds that.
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
	// The sentence of the reader as owner comes with the deal, and only when its
	// fingerprint is the one the standing has now. One statement, no more.
	reader := ids.Nil
	if actor, ok := principal.Actor(ctx); ok {
		reader = actor.UserID
	}
	current := `h.fingerprint = ` + generatedsummary.DealAdviceFingerprintSQL("d") + ` AND h.text <> ''`
	readerArg := arg(reader)
	query := `SELECT d.id, d.standing, d.standing_state, d.standing_due_at, d.standing_due_has_time,
			d.standing_event_at, d.standing_version, d.standing_computed_at,
			CASE WHEN ` + current + ` THEN h.text END, CASE WHEN ` + current + ` THEN h.seen END,
			CASE WHEN ` + current + ` THEN h.language END, CASE WHEN ` + current + ` THEN h.written_at END
		FROM deal d
		LEFT JOIN deal_advice h ON h.deal_id = d.id AND h.owner_id = d.owner_id
		 AND h.owner_id = $` + fmt.Sprint(readerArg) + `
		WHERE ` + where
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read stored standings: %w", err)
	}
	defer rows.Close()
	out := map[ids.UUID]StoredStanding{}
	for rows.Next() {
		var row StoredStanding
		var text, language *string
		var seen []ids.UUID
		var writtenAt *time.Time
		if err := rows.Scan(&row.DealID, &row.Document, &row.State, &row.DueAt, &row.DueHasTime,
			&row.EventAt, &row.Version, &row.ComputedAt, &text, &seen, &language, &writtenAt); err != nil {
			return nil, err
		}
		if text != nil && language != nil && writtenAt != nil {
			row.Advice = &StoredAdvice{Text: *text, Seen: seen, Language: *language, WrittenAt: *writtenAt}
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

// OpenDealsDueTx lists the open deals whose stored boundary has come, soonest
// first. Each is recomputed, which moves its boundary on.
func (s *Store) OpenDealsDueTx(ctx context.Context, tx pgx.Tx, now time.Time, limit int) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM deal
		WHERE status = 'open' AND archived_at IS NULL AND standing_boundary_at IS NOT NULL AND standing_boundary_at <= $1
		ORDER BY standing_boundary_at, id LIMIT $2`, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list the open deals past their boundary: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// OpenDealsToStandTx pages the open deals in id order. With missingOnly it
// lists those with no standing at the given rule version. Without it, a deal
// that lost its owner and still holds a standing is listed too, so the
// recompute clears it.
func (s *Store) OpenDealsToStandTx(ctx context.Context, tx pgx.Tx, after ids.UUID, limit int, missingOnly bool, version int) ([]ids.UUID, error) {
	if err := auth.RequireSystem(ctx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM deal
		WHERE status = 'open' AND archived_at IS NULL AND id > $1
		  AND (owner_id IS NOT NULL OR (NOT $2 AND standing IS NOT NULL))
		  AND (NOT $2 OR standing_version IS DISTINCT FROM $3)
		ORDER BY id LIMIT $4`, after, missingOnly, version, limit)
	if err != nil {
		return nil, fmt.Errorf("list the open deals to recompute: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}
