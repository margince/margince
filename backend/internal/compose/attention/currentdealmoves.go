// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"context"
	"errors"
	"log/slog"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

const (
	sourceDealAdvice       = "deal_advice"
	sourceContactEmployers = "contact_employers"
)

// readingDealMoves reads the current advice for the deal rows a page shows, in
// one batch. A deal the cut left out costs no read. A deal the backlog tail
// reached is advised as it would be on the ranked page.
func (s *Service) readingDealMoves(
	ctx context.Context, rows []crmcontracts.WorklistItem,
) *crmcontracts.WorklistSourceUnavailable {
	defer timeStage(ctx, "deal_moves")()
	err := s.nameTheStep(ctx, rows)
	if err == nil {
		return nil
	}
	reason := crmcontracts.WorklistSourceUnavailableReasonFailed
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		reason = crmcontracts.WorklistSourceUnavailableReasonWithheld
	}
	rowless := false
	note := &crmcontracts.WorklistSourceUnavailable{Source: sourceDealAdvice, Reason: reason, ContributesRows: &rowless}
	if reason == crmcontracts.WorklistSourceUnavailableReasonFailed {
		slog.Log(ctx, laneFailureLevel(ctx), "current deal advice could not be checked", "error", err)
	}
	return note
}
