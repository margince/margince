// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// DealVerdict is Margince's last reading of one deal's evidence. It is kept
// on the deal's receipt, so a deal whose evidence has not moved is not read again.
type DealVerdict struct {
	DealID ids.UUID
	// Fingerprint is the deal's viability fingerprint now. It is stored only
	// when the deal has no receipt yet, so the freshness check reads the deal
	// as unchanged until its evidence moves.
	Fingerprint   string
	InputChecksum string
	BasisDigest   string
	AssessedAt    time.Time
	// NextDueAt is when the clock alone makes the deal worth reading again.
	NextDueAt *time.Time
	Actions   json.RawMessage
}

// RecordVerdict stores a deal's verdict on its receipt. A deal the input check
// has not walked gets an unknown receipt that names no run; the check's next
// pass replaces everything but the verdict.
func (s *Store) RecordVerdict(ctx context.Context, tx pgx.Tx, v DealVerdict) error {
	if err := auth.Require(ctx, "forecast", principal.ActionCreate); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO assurance_deal_receipt
		    (deal_id, run_id, outcome, policy_version, input_fingerprint,
		     verdict_input_checksum, verdict_basis_digest,
		     verdict_assessed_at, verdict_next_due_at, verdict_actions)
		VALUES ($1, NULL, $2, $3, $4, $6, $7, $5, $8, $9)
		ON CONFLICT (deal_id) DO UPDATE
		SET verdict_input_checksum = EXCLUDED.verdict_input_checksum,
		    verdict_basis_digest = EXCLUDED.verdict_basis_digest,
		    verdict_assessed_at = EXCLUDED.verdict_assessed_at,
		    verdict_next_due_at = EXCLUDED.verdict_next_due_at,
		    verdict_actions = EXCLUDED.verdict_actions,
		    updated_at = now()`,
		v.DealID, string(viability.OutcomeUnknown), viability.PolicyVersion, v.Fingerprint, v.AssessedAt,
		v.InputChecksum, v.BasisDigest, v.NextDueAt, v.Actions)
	if err != nil {
		return fmt.Errorf("assurance: recording the deal verdict: %w", err)
	}
	return nil
}

// RecordVerdictMissed notes an attempt that left no verdict, beside the last
// one. A verdict or a note stored after the attempt stands as it is.
func (s *Store) RecordVerdictMissed(
	ctx context.Context, tx pgx.Tx, dealID ids.UUID, fingerprint string, at time.Time, missed json.RawMessage,
) error {
	if err := auth.Require(ctx, "forecast", principal.ActionCreate); err != nil {
		return err
	}
	// A receipt written before the object shape holds the bare list of actions.
	_, err := tx.Exec(ctx, `
		INSERT INTO assurance_deal_receipt AS r
		    (deal_id, run_id, outcome, policy_version, input_fingerprint, verdict_actions)
		VALUES ($1, NULL, $2, $3, $4, jsonb_build_object('missed', $5::jsonb))
		ON CONFLICT (deal_id) DO UPDATE
		SET verdict_actions = (CASE WHEN jsonb_typeof(r.verdict_actions) = 'array'
		        THEN jsonb_build_object('actions', r.verdict_actions)
		        ELSE coalesce(r.verdict_actions, '{}'::jsonb) END) || jsonb_build_object('missed', $5::jsonb),
		    updated_at = now()
		WHERE (r.verdict_assessed_at IS NULL OR r.verdict_assessed_at < $6)
		  AND coalesce((r.verdict_actions->'missed'->>'at')::timestamptz < $6, true)`,
		dealID, string(viability.OutcomeUnknown), viability.PolicyVersion, fingerprint, missed, at)
	if err != nil {
		return fmt.Errorf("assurance: noting a missed deal verdict: %w", err)
	}
	return nil
}
