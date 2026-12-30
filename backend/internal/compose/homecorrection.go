// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// CorrectionPreview shows how company policy limits the owner’s saved choice.
type CorrectionPreview struct {
	intent                                        bool
	Correction                                    string
	Saved, Inherited, Effective, Requested, After bool
	Locked                                        string
	policy                                        approvals.PersonalPolicy
}

// PreviewCorrection reads the same policy as the approval queue.
func (s HomeLayouts) PreviewCorrection(ctx context.Context, correction string, automatic bool) (CorrectionPreview, error) {
	return s.correction(ctx, correction, automatic, nil)
}

// ConfirmCorrection checks that the preview still applies before saving.
func (s HomeLayouts) ConfirmCorrection(ctx context.Context, preview CorrectionPreview) error {
	_, err := s.correction(ctx, preview.Correction, preview.intent, &preview)
	return err
}

func (s HomeLayouts) correction(ctx context.Context, correction string, on bool, expected *CorrectionPreview) (CorrectionPreview, error) {
	if !slices.Contains(verdictCorrections, correction) {
		return CorrectionPreview{}, apperrors.ErrInvalidArgument
	}
	var preview CorrectionPreview
	err := s.withReader(ctx, func(live context.Context, tx pgx.Tx, _ ids.UUID) error {
		if !auth.AllowsWrite(live, "deal", principal.ActionUpdate) {
			return apperrors.ErrPermissionDenied
		}
		p, err := approvals.PersonalPolicyTx(live, tx, deals.VerdictSwitch(correction))
		if err != nil {
			return err
		}
		enabled, err := correctionEnabled(live, tx, correction)
		if err != nil {
			return err
		}
		preview = CorrectionPreview{Correction: correction, intent: on, Requested: on}
		preview.applyPolicy(p, enabled)
		if expected == nil {
			return nil
		}
		if *expected != preview {
			return apperrors.ErrConflict
		}
		if on && !preview.After {
			return apperrors.ErrPermissionDenied
		}
		return p.ConfirmTx(live, tx, on)
	})
	if err != nil {
		return CorrectionPreview{}, err
	}
	return preview, nil
}

func correctionEnabled(ctx context.Context, tx pgx.Tx, correction string) (bool, error) {
	enabled, err := config.StoredApplyTx(ctx, tx, config.Bound(ctx), deals.MaintenanceWritesEnabled)
	if err != nil || !enabled || correction != deals.VerdictStageMoveCorrection {
		return enabled, err
	}
	return config.StoredApplyTx(ctx, tx, config.Bound(ctx), deals.StageAutopilotEnabled)
}

func (preview *CorrectionPreview) applyPolicy(p approvals.PersonalPolicy, enabled bool) {
	preview.policy = p
	preview.Saved, preview.Inherited = p.Saved, p.Inherited
	switch {
	case !enabled || !p.Enabled:
		preview.Locked = "company-policy"
	case p.Muted:
		preview.Locked = "muted"
	default:
		preview.After, preview.Effective = preview.Requested, p.Saved
	}
}
