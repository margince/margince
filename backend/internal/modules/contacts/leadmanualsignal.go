// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Manual scoring input (S-E13.6, ADR-0105/A156): what a rep knows and
// capture cannot fetch — a traffic band, an employee count, a budget hint.
//
// It feeds the same transparent weighted score as an auto-captured signal
// and appears in the decomposition as its own human-provided factor, never
// blended into a machine one. The written reason is mandatory: a scoring
// input nobody can account for is the thing this feature exists to end.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// The audit and problem-field keys this surface spells more than once.
// Named so the audit trail and the 422 body cannot drift apart from the
// wire field they both describe.
// Held by: TestAClaimedSpellingIsTheOnlySpellingWhereItIsUsed (backend/gates/claimedspelling_test.go)
const (
	auditKeyManualSignal  = "manual_signal"
	auditKeyManualSignals = "manual_signals"
	fieldKeyFactor        = "factor"
	fieldKeyReason        = "reason"
)

// SetLeadManualSignalInput is one human-supplied factor.
type SetLeadManualSignalInput struct {
	Factor     string
	Band       string
	SignalKind string
	Confidence *float32
	Reason     string
}

// SetLeadManualSignal enters or replaces a rep's input for one factor.
func (s *Store) SetLeadManualSignal(ctx context.Context, leadID ids.LeadID, in SetLeadManualSignalInput) (crmcontracts.LeadManualSignal, error) {
	if err := auth.Require(ctx, "lead", principal.ActionUpdate); err != nil {
		return crmcontracts.LeadManualSignal{}, err
	}
	points, known, valid := leadSignalPoints(in.Factor, in.Band)
	if !known {
		return crmcontracts.LeadManualSignal{}, &UnknownLeadFactorError{Factor: in.Factor}
	}
	if !valid {
		return crmcontracts.LeadManualSignal{}, &InvalidLeadBandError{Factor: in.Factor, Band: in.Band}
	}
	if in.Factor == buyerEvidence && in.SignalKind != "fact" {
		return crmcontracts.LeadManualSignal{}, &values.ParseError{Field: "signal_kind", Code: codeRequired, Message: "Verify what the buyer confirmed before recording buyer evidence."}
	}
	// The store owns the evidence rule so every caller, HTTP or not, meets it.
	// The marker and the retired stock sentences are refused too, so a cached
	// older form cannot recreate evidence-less rows after the repair ran.
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Reason == "" || in.Reason == ManualSignalNoEvidence || slices.Contains(stockManualSignalReasons, in.Reason) {
		return crmcontracts.LeadManualSignal{}, &ReasonRequiredError{}
	}
	// set_by is stamped from the authenticated principal, never a request
	// field: the whole value of a manual factor is knowing whose judgement
	// it was. An agent acting for a human records that human.
	actor, ok := principal.Actor(ctx)
	if !ok {
		return crmcontracts.LeadManualSignal{}, apperrors.ErrPermissionDenied
	}
	setBy := actor.UserID
	if setBy.IsZero() {
		setBy = actor.OnBehalfOf
	}
	if setBy.IsZero() {
		return crmcontracts.LeadManualSignal{}, fmt.Errorf(
			"%w: a manual scoring input needs a human behind it", apperrors.ErrPermissionDenied)
	}

	var out crmcontracts.LeadManualSignal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.HoldWritableLive(ctx, tx, "lead", leadID.UUID); err != nil {
			return err
		}
		// And held: Art. 17 anonymization DELETEs the lead's score history and
		// manual signals, so a row written after that commit restores the
		// erased subject's scoring — a factors JSON carrying the ids of
		// activities they took part in, or a colleague's written judgement
		// naming them. The probe reads a snapshot; this holds the row.
		// The auto value wins (ADR-0105 §4), so a factor the model already
		// fetches cannot be hand-set: accepting it would let an estimate
		// outrank a fact one request after the rule says otherwise. A rep who
		// disagrees with a fetched fact is overruling the MODEL, which is
		// what the Commercial Judgement override on the lead is for.
		superseded, err := factorIsAutoSourced(ctx, tx, leadID, in.Factor)
		if err != nil {
			return err
		}
		if superseded {
			return &FactorAutoSourcedError{Factor: in.Factor}
		}
		before, err := replaceLiveManualSignal(ctx, tx, leadID, in.Factor)
		if err != nil {
			return err
		}
		row := tx.QueryRow(ctx,
			`INSERT INTO lead_manual_signal (lead_id, factor, band, points, signal_kind, confidence, reason, set_by)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			 RETURNING factor, band, points, signal_kind, confidence, reason, set_by, set_at,
			           superseded_at, superseded_by`,
			leadID, in.Factor, in.Band, points, in.SignalKind, in.Confidence, in.Reason, setBy)
		if err := scanManualSignal(row, &out); err != nil {
			return err
		}
		// What the factor held before is the input this one replaced — read out
		// of the row it withdrew, not re-queried, so the two describe one
		// transaction. A factor nobody had answered records an explicit null:
		// "there was no input" and "nobody looked" are different answers.
		auditID, err := storekit.Audit(ctx, tx, "update", "lead", leadID.UUID,
			before,
			map[string]any{auditKeyManualSignal: manualSignalImage(in.Factor, in.Band, points, in.Reason)})
		if err != nil {
			return err
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, leadID.UUID, crmcontracts.PublicEventLeadUpdated{
			ChangedFields: map[string]any{eventKeyDelta: map[string]any{auditKeyManualSignal: in.Factor}},
		}); err != nil {
			return err
		}
		return recomputeLeadScoreTx(ctx, tx, leadID, time.Now().UTC())
	})
	if err != nil {
		return crmcontracts.LeadManualSignal{}, err
	}
	return out, nil
}

// replaceLiveManualSignal withdraws the live band for one factor and answers
// what it held. One LIVE band per factor: re-setting replaces. The superseded
// rows stay, which is why this deletes only the live one.
//
// The prior state comes back from the DELETE itself rather than from a read
// before it: a separate SELECT would describe the row as some other statement
// left it, and the audit row would then claim a transition that never happened.
func replaceLiveManualSignal(ctx context.Context, tx pgx.Tx, leadID ids.LeadID, factor string) (map[string]any, error) {
	var band, reason string
	var points int
	err := tx.QueryRow(ctx,
		`DELETE FROM lead_manual_signal WHERE lead_id = $1 AND factor = $2 AND superseded_at IS NULL
		 RETURNING band, points, reason`, leadID, factor).Scan(&band, &points, &reason)
	if errors.Is(err, pgx.ErrNoRows) {
		// A factor nobody had answered records an explicit null: "there was no
		// input" and "nobody looked" are different answers, and only the first
		// is what this branch means.
		return map[string]any{auditKeyManualSignal: nil}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("replace manual signal: %w", err)
	}
	return map[string]any{auditKeyManualSignal: manualSignalImage(factor, band, points, reason)}, nil
}

// manualSignalImage is the audit shape of one human-supplied factor, spelled
// once so the before and after images of a replacement cannot describe the same
// row differently.
func manualSignalImage(factor, band string, points int, reason string) map[string]any {
	return map[string]any{
		fieldKeyFactor: factor, "band": band, "points": points, fieldKeyReason: reason,
	}
}

// ListLeadManualSignals returns the stored qualification evidence exactly as
// entered, including retained rows an automatic source later superseded.
func (s *Store) ListLeadManualSignals(ctx context.Context, leadID ids.LeadID) ([]crmcontracts.LeadManualSignal, error) {
	if err := auth.Require(ctx, "lead", principal.ActionRead); err != nil {
		return nil, err
	}
	var signals []crmcontracts.LeadManualSignal
	err := s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.EnsureVisibleExisting(ctx, tx, "lead", leadID.UUID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT factor, band, points, signal_kind, confidence, reason, set_by, set_at,
			        superseded_at, superseded_by
			   FROM lead_manual_signal
			  WHERE lead_id = $1
			  ORDER BY (superseded_at IS NULL) DESC, set_at DESC, factor`, leadID)
		if err != nil {
			return fmt.Errorf("read manual signals: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var signal crmcontracts.LeadManualSignal
			if err := scanManualSignal(rows, &signal); err != nil {
				return err
			}
			signals = append(signals, signal)
		}
		return rows.Err()
	})
	if signals == nil {
		signals = []crmcontracts.LeadManualSignal{}
	}
	return signals, err
}

// ClearLeadManualSignal withdraws a rep's live input for one factor.
//
// Clearing withdraws a CURRENT input. Where there is none — the auto value
// already took the factor over — this succeeds having done nothing, rather
// than 404ing at a rep for the absence of a row they did not know was gone.
// Superseded rows are history and this path never deletes them.
func (s *Store) ClearLeadManualSignal(ctx context.Context, leadID ids.LeadID, factor string) error {
	if err := auth.Require(ctx, "lead", principal.ActionUpdate); err != nil {
		return err
	}
	if _, known, _ := leadSignalPoints(factor, ""); !known {
		return &UnknownLeadFactorError{Factor: factor}
	}
	return s.tx(ctx, func(tx pgx.Tx) error {
		if err := auth.HoldWritableLive(ctx, tx, "lead", leadID.UUID); err != nil {
			return err
		}
		// And held, for the reason SetLeadManualSignal states.
		tag, err := tx.Exec(ctx,
			`DELETE FROM lead_manual_signal WHERE lead_id = $1 AND factor = $2 AND superseded_at IS NULL`,
			leadID, factor)
		if err != nil {
			return fmt.Errorf("clear manual signal: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		auditID, err := storekit.Audit(ctx, tx, "update", "lead", leadID.UUID,
			map[string]any{auditKeyManualSignal: factor}, nil)
		if err != nil {
			return err
		}
		if err := storekit.EmitEvent(ctx, tx, auditID, leadID.UUID, crmcontracts.PublicEventLeadUpdated{
			ChangedFields: map[string]any{eventKeyDelta: map[string]any{"manual_signal_cleared": factor}},
		}); err != nil {
			return err
		}
		return recomputeLeadScoreTx(ctx, tx, leadID, time.Now().UTC())
	})
}

// factorIsAutoSourced reports whether an auto value has taken this factor
// over — recorded as a superseded row naming what replaced the estimate.
func factorIsAutoSourced(ctx context.Context, tx pgx.Tx, leadID ids.LeadID, factor string) (bool, error) {
	var exists bool
	err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM lead_manual_signal
		                 WHERE lead_id = $1 AND factor = $2 AND superseded_at IS NOT NULL)`,
		leadID, factor).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check auto-sourced factor: %w", err)
	}
	return exists, nil
}

// leadManualFactors reads the live human-provided factors for the score.
func leadManualFactors(ctx context.Context, tx pgx.Tx, leadID ids.LeadID) ([]ScoreFactor, error) {
	rows, err := tx.Query(ctx,
		`SELECT factor, band, points, set_by, signal_kind, reason FROM lead_manual_signal
		  WHERE lead_id = $1 AND superseded_at IS NULL
		  ORDER BY factor`, leadID)
	if err != nil {
		return nil, fmt.Errorf("read manual signals: %w", err)
	}
	defer rows.Close()
	var out []ScoreFactor
	for rows.Next() {
		var f ScoreFactor
		var factor, band string
		var points int
		if err := rows.Scan(&factor, &band, &points, &f.SetBy, &f.SignalKind, &f.Reason); err != nil {
			return nil, fmt.Errorf("scan manual signal: %w", err)
		}
		// Prefixed so a reader never mistakes a human's input for something
		// the system observed — the two are shown apart (AC-S7a). The prefix
		// says a human said it; the three columns beside it say WHICH human
		// and how certain they were, which the same criterion asks for and
		// which a reader deciding whether to trust the number needs.
		f.Factor = "manual:" + factor
		if factor == buyerEvidence {
			f.Factor = buyerFactorPrefix + band
		}
		f.Points = float64(points)
		out = append(out, f)
	}
	return out, rows.Err()
}

func scanManualSignal(row pgx.Row, out *crmcontracts.LeadManualSignal) error {
	var kind string
	err := row.Scan(&out.Factor, &out.Band, &out.Points, &kind,
		&out.Confidence, &out.Reason, &out.SetBy, &out.SetAt,
		&out.SupersededAt, &out.SupersededBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("write manual signal: %w", err)
	}
	out.SignalKind = crmcontracts.LeadManualSignalKind(kind)
	return nil
}
