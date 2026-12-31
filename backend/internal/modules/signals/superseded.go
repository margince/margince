// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ResolutionSourceNewerReading resolves a finding its producer has since read
// the other way.
const ResolutionSourceNewerReading = "newer_reading"

// StatedFinding names what a stored signal says, for a producer whose later
// readings can repeat it or contradict it.
type StatedFinding struct {
	Kind      string
	CompanyID ids.UUID
	// Fingerprint reaches a signal stored without its summary's parts.
	Fingerprint string
	// SummaryParams reaches a signal a merge moved onto this company, whose
	// fingerprint still names the merged one.
	SummaryParams json.RawMessage
}

func (finding StatedFinding) liveSignalWhere(arg func(any) string) string {
	return `resolved_company_id = ` + arg(finding.CompanyID) + ` AND kind = ` + arg(finding.Kind) + `
		   AND archived_at IS NULL
		   AND (fingerprint = ` + arg(finding.Fingerprint) + ` OR summary_params @> ` + arg(finding.SummaryParams) + `::jsonb)`
}

// ResolveSupersededTx resolves as the producer ctx carries, and only open
// signals: one that somebody already settled keeps their answer.
func ResolveSupersededTx(ctx context.Context, tx pgx.Tx, finding StatedFinding) error {
	if err := auth.Require(ctx, entitySignal, principal.ActionUpdate); err != nil {
		return err
	}
	var args []any
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	query := `
		SELECT id FROM signal
		 WHERE status = 'open' AND ` + finding.liveSignalWhere(arg) + `
		 ORDER BY id`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("find the signals a newer reading contradicts: %w", err)
	}
	superseded, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return fmt.Errorf("read the signals a newer reading contradicts: %w", err)
	}
	for _, id := range superseded {
		if _, err := settleSignalTx(ctx, tx, id, statusMove{from: statusOpen, to: statusResolved, source: ResolutionSourceNewerReading}); err != nil {
			return err
		}
	}
	return nil
}

type statedSignal struct {
	id     ids.UUID
	status string
	read   readColumns
}

// RestateTx reports whether a live signal already states the finding. One that
// only a newer reading had resolved is opened again, as of this reading.
func RestateTx(ctx context.Context, tx pgx.Tx, finding StatedFinding, evidence []DerivedEvidence, detectedAt time.Time) (bool, error) {
	if err := auth.Require(ctx, entitySignal, principal.ActionUpdate); err != nil {
		return false, err
	}
	stated, err := lockStatedSignals(ctx, tx, finding)
	if err != nil || len(stated) == 0 {
		return false, err
	}
	latest := stated[0]
	for _, signal := range stated {
		if signal.status == statusOpen {
			return true, nil
		}
		if signal.read.detectedAt.After(latest.read.detectedAt) {
			latest = signal
		}
	}
	reopens, err := onlyNewerReadingSettled(ctx, tx, stated)
	if err != nil || !reopens {
		return true, err
	}
	next := readColumns{detectedAt: detectedAt, evidence: latest.read.evidence}
	if len(evidence) > 0 {
		if next.evidence, err = json.Marshal(derivedEvidenceRows(evidence)); err != nil {
			return false, fmt.Errorf("encode the evidence of a repeated finding: %w", err)
		}
	}
	_, err = settleSignalTx(ctx, tx, latest.id, statusMove{
		from: latest.status, to: statusOpen, restated: &restatedColumns{before: latest.read, after: next},
	})
	return true, err
}

func lockStatedSignals(ctx context.Context, tx pgx.Tx, finding StatedFinding) ([]statedSignal, error) {
	var args []any
	arg := func(v any) string { args = append(args, v); return fmt.Sprintf("$%d", len(args)) }
	query := `
		SELECT id, status, detected_at, evidence FROM signal
		 WHERE ` + finding.liveSignalWhere(arg) + `
		 ORDER BY id FOR UPDATE`
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("find the signals that state a finding: %w", err)
	}
	stated, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (statedSignal, error) {
		var s statedSignal
		err := row.Scan(&s.id, &s.status, &s.read.detectedAt, &s.read.evidence)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the signals that state a finding: %w", err)
	}
	return stated, nil
}

// onlyNewerReadingSettled needs its own statement to see the answer of a colleague
// the lock waited for. That answer can have the earlier created_at, so status counts too.
func onlyNewerReadingSettled(ctx context.Context, tx pgx.Tx, stated []statedSignal) (bool, error) {
	settled := make([]ids.UUID, 0, len(stated))
	for _, signal := range stated {
		if signal.status != statusResolved {
			return false, nil
		}
		settled = append(settled, signal.id)
	}
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT ON (signal_id) source FROM signal_resolution
		 WHERE signal_id = ANY($1) AND outcome IS NOT NULL
		 ORDER BY signal_id, created_at DESC, id DESC`, settled)
	if err != nil {
		return false, fmt.Errorf("find who settled a finding: %w", err)
	}
	sources, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, fmt.Errorf("read who settled a finding: %w", err)
	}
	byAnother := func(source string) bool { return source != ResolutionSourceNewerReading }
	return len(sources) == len(stated) && !slices.ContainsFunc(sources, byAnother), nil
}
