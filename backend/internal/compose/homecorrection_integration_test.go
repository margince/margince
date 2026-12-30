// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

func TestHomeSettingsAndTheApprovalQueueShareDealChoices(t *testing.T) {
	t.Parallel()
	v := setupDealVerdict(t)
	ctx := v.owner(t)
	s := HomeLayouts{DB: InstallationDB(v.Pool)}
	existing := approvals.NewService(s.DB)
	for _, correction := range verdictCorrections {
		kind := deals.VerdictSwitch(correction)
		if _, err := existing.SetAutoApply(ctx, kind, false); err != nil {
			t.Fatal(err)
		}
		before, err := s.PreviewCorrection(ctx, correction, true)
		if err != nil || before.Saved || before.Effective || before.Inherited {
			t.Fatalf("%s old choice %+v %v", kind, before, err)
		}
		if before.Locked != "" {
			if err := s.ConfirmCorrection(ctx, before); !errors.Is(err, apperrors.ErrPermissionDenied) {
				t.Fatalf("company limit: %v", err)
			}
			continue
		}
		if err := s.ConfirmCorrection(ctx, before); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfirmCorrection(ctx, before); !errors.Is(err, apperrors.ErrConflict) {
			t.Fatalf("stale confirmation: %v", err)
		}
		if mode, err := existing.AutoApplyMode(ctx, kind); err != nil || mode != approvals.ModeAuto {
			t.Fatalf("old writer sees %s: %v", mode, err)
		}
	}
	if _, err := existing.SetAutoApply(ctx, deals.CloseDateCorrectionKind, false); err != nil {
		t.Fatal(err)
	}
	switches, err := (MailControls{DB: s.DB}).Corrections(ctx)
	if err != nil || switches[deals.VerdictCloseDateCorrection] || !switches[deals.VerdictAmountCorrection] {
		t.Fatalf("independent choices: %+v %v", switches, err)
	}
}
