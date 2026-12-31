// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package approvals

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// PersonalPolicy preserves the owner’s choice even while automatic work is paused.
type PersonalPolicy struct {
	Saved, Inherited, Muted, Enabled bool
	owner                            ids.UUID
	kind                             string
}

// PersonalPolicyTx locks the reader’s choice until the preview or change finishes.
func PersonalPolicyTx(ctx context.Context, tx pgx.Tx, kind string) (PersonalPolicy, error) {
	if err := auth.RequireHuman(ctx); err != nil {
		return PersonalPolicy{}, err
	}
	reader, err := auth.OwnSeat(ctx)
	if err != nil {
		return PersonalPolicy{}, err
	}
	if !AutoApplyKinds[kind] {
		return PersonalPolicy{}, apperrors.ErrNotFound
	}
	if err := lockPersonalPolicy(ctx, tx, reader, kind); err != nil {
		return PersonalPolicy{}, err
	}
	p := PersonalPolicy{owner: reader, kind: kind}
	p.Enabled, err = AutoApplyEnabledTx(ctx, tx)
	if err != nil {
		return PersonalPolicy{}, err
	}
	p.Muted, err = preferenceMuted(ctx, tx, reader, kind)
	if err != nil {
		return PersonalPolicy{}, err
	}
	var mode AutonomyMode
	err = tx.QueryRow(ctx, `SELECT mode FROM approval_autonomy_policy WHERE user_id=@reader AND kind=@kind`, pgx.StrictNamedArgs{preferenceReaderKey: reader, approvalKeyKind: kind}).Scan(&mode)
	if errors.Is(err, pgx.ErrNoRows) {
		p.Inherited = true
		mode = unsetAutonomy(kind)
	} else if err != nil {
		return PersonalPolicy{}, err
	}
	p.Saved = mode == ModeAuto
	return p, nil
}

func setAutoApplyLocked(ctx context.Context, tx pgx.Tx, reader ids.UUID, kind string, on bool) error {
	muted, err := preferenceMuted(ctx, tx, reader, kind)
	if err != nil {
		return err
	}
	if on && muted {
		return fmt.Errorf("restore this kind in your queue before enabling automatic changes: %w", apperrors.ErrConflict)
	}
	mode := ModeManual
	if on {
		mode = ModeAuto
	}
	return writeAutonomyMode(ctx, tx, reader, kind, mode)
}

// ConfirmTx rejects a changed choice or a newly restricted policy.
func (p PersonalPolicy) ConfirmTx(ctx context.Context, tx pgx.Tx, on bool) error {
	current, err := PersonalPolicyTx(ctx, tx, p.kind)
	if err != nil {
		return err
	}
	if p != current {
		return apperrors.ErrConflict
	}
	if on && !current.Enabled {
		return apperrors.ErrPermissionDenied
	}
	if err := setAutoApplyLocked(ctx, tx, p.owner, p.kind, on); err != nil {
		return err
	}
	const kindKey = "approval_kind"
	audit, err := storekit.Audit(ctx, tx, "update", "user", p.owner, map[string]any{kindKey: p.kind, "automatic": p.Saved}, map[string]any{kindKey: p.kind, "automatic": on})
	if err != nil {
		return err
	}
	return storekit.EmitEvent(ctx, tx, audit, p.owner, eventsapi.PublicEventApprovalPreferenceChanged{Kind: p.kind})
}
