// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package signals

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	signalsapi "github.com/margince/margince/backend/internal/contracts/signals"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/signaltypes"
)

// signalPatch turns an update request into the column changes it makes,
// refusing a kind or evidence move the caller may not make.
func signalPatch(ctx context.Context, tx pgx.Tx, current signalsapi.Signal, in UpdateSignalInput) (*storekit.Patch, error) {
	p := storekit.NewPatch()
	// The audit before-image is where the old kind and evidence stay readable,
	// so an erasure of the subject withholds them (privacy.tombstoneSubjectSignals).
	// A client echoing the kind it read is not a correction, so only a move is checked.
	// Triage is open to an agent at its own tier. Moving a kind or replacing
	// evidence is not triage, and the allow list is the human principal alone.
	if (in.Kind != nil && *in.Kind != string(current.Kind)) || in.Evidence != nil {
		if actor, ok := principal.Actor(ctx); !ok || actor.Type != principal.PrincipalHuman {
			return nil, fmt.Errorf("a signal's kind and evidence are a human's to change: %w", apperrors.ErrPermissionDenied)
		}
	}
	if in.Kind != nil {
		// An extension signal keeps its kind: moved to a core kind it would
		// keep its layout members, which the erasure path finds by kind.
		if *in.Kind != string(current.Kind) &&
			(signaltypes.IsExtensionName(string(current.Kind)) || !slices.Contains(correctableKinds, *in.Kind)) {
			return nil, &InvalidSignalKindError{}
		}
		p.Set("kind", string(current.Kind), *in.Kind)
	}
	if in.Evidence != nil {
		if err := setSignalEvidence(ctx, tx, p, current, *in.Evidence); err != nil {
			return nil, err
		}
	}
	if in.Status != nil {
		p.Set("status", string(current.Status), *in.Status)
	}
	if in.Severity != nil {
		p.Set("severity", string(current.Severity), *in.Severity)
	}
	return p, nil
}

// setSignalEvidence stages a replacement of a core signal's evidence. An
// extension signal's evidence follows its declared layout and carries core's
// provenance, which a replacement would drop.
func setSignalEvidence(ctx context.Context, tx pgx.Tx, p *storekit.Patch, current signalsapi.Signal, evidence []signalsapi.SignalEvidence) error {
	if err := refuseReservedEvidence(evidence); err != nil || signaltypes.IsExtensionName(string(current.Kind)) {
		return &InvalidExtensionSignalError{Field: signalEvidenceArg, Reason: "the evidence of an extension signal cannot be replaced, and a request may not carry fields or provenance"}
	}
	if err := ensureEvidenceBuyers(ctx, tx, evidence); err != nil {
		return err
	}
	p.Set(signalEvidenceArg, current.Evidence, evidence)
	return nil
}

// appendSignalOutcome records the human-outcome row a triage move adds to
// signal_resolution. A status that stays put, or is no outcome, adds none.
func appendSignalOutcome(ctx context.Context, tx pgx.Tx, id ids.SignalID, in UpdateSignalInput, current signalsapi.Signal, actor principal.Principal) error {
	if in.Status == nil || !humanOutcomes[*in.Status] || *in.Status == string(current.Status) {
		return nil
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO signal_resolution (id, signal_id, outcome, note, resolved_by, source, captured_by)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		ids.NewV7(), id, *in.Status, in.Note,
		resolvedByOf(actor), "manual", actor.ID); err != nil {
		return fmt.Errorf("append signal outcome: %w", err)
	}
	return nil
}
