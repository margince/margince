// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

// How a human answered a signal, joined onto the signal's own read.
//
// The rows have been written on every human resolution since the table existed
// and read by nothing: the note explaining WHY a signal was dismissed was
// recorded and then invisible to the next reader of it.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// newestOutcomeFirst passes over the resolver's match rows, which carry no outcome.
const newestOutcomeFirst = `outcome IS NOT NULL ORDER BY signal_id, created_at DESC, id DESC`

type signalOutcome struct {
	signal     ids.UUID
	outcome    string
	note       *string
	resolvedBy *ids.UUID
	source     string
	capturedBy string
}

// appendOutcome needs the signal's row lock held. The database clock then dates
// the outcomes in write order; now() would date them by when each transaction began.
func appendOutcome(ctx context.Context, tx pgx.Tx, in signalOutcome) error {
	var args []any
	arg := func(value any) string { args = append(args, value); return fmt.Sprintf("$%d", len(args)) }
	statement := `INSERT INTO signal_resolution (id, signal_id, outcome, note, resolved_by, source, captured_by, created_at)
 VALUES (` + arg(ids.NewV7()) + `, ` + arg(in.signal) + `, ` + arg(in.outcome) + `, ` + arg(in.note) + `, ` +
		arg(in.resolvedBy) + `, ` + arg(in.source) + `, ` + arg(in.capturedBy) + `, clock_timestamp())`
	if _, err := tx.Exec(ctx, statement, args...); err != nil {
		return fmt.Errorf("append the signal outcome: %w", err)
	}
	return nil
}

// signalResolutionJoin attaches the LATEST answer on a signal that is not open.
//
// LEFT JOIN LATERAL and not a join on the table: a signal reopened and resolved
// again has more than one row, and a plain join would return the signal once per
// answer. Every append is kept — the earlier ones are the audit's to show — and
// the read says how the signal stands now.
const signalResolutionJoin = `
	LEFT JOIN LATERAL (
		SELECT outcome, note, resolved_by, created_at
		  FROM signal_resolution
		 WHERE signal_id = s.id AND ` + newestOutcomeFirst + `
		 LIMIT 1
	) r ON s.status <> 'open'`

// signalResolutionColumns are r's half of the projection, in scanSignal's order.
const signalResolutionColumns = `r.outcome, r.note, r.resolved_by, r.created_at`

// resolutionFrom assembles the contract object, or nothing.
//
// The four columns arrive NULL together — the lateral join found no answer —
// and an object of zero values would read as an answer somebody gave.
func resolutionFrom(outcome, note *string, by *ids.UUID, at *time.Time) *signalsapi.SignalResolution {
	if outcome == nil || at == nil {
		return nil
	}
	resolution := &signalsapi.SignalResolution{
		Outcome:    signalsapi.SignalResolutionOutcome(*outcome),
		Note:       note,
		ResolvedAt: *at,
	}
	if by != nil {
		id := openapi_types.UUID(*by)
		resolution.ResolvedBy = &id
	}
	return resolution
}
