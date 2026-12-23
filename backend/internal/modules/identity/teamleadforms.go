// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// LeadFormsClaimedBy names the website forms whose new leads a team claims,
// injected because webforms owns them.
type LeadFormsClaimedBy func(ctx context.Context, tx pgx.Tx, team ids.UUID) ([]string, error)

// WithLeadForms connects a team's archiving to the forms that rely on it.
func (s *Service) WithLeadForms(claimed LeadFormsClaimedBy) *Service {
	s.leadForms = claimed
	return s
}

// refuseArchivingAClaimTeamTx keeps a form from sending its leads to a team
// that no longer tells anyone.
func (s *Service) refuseArchivingAClaimTeamTx(ctx context.Context, tx pgx.Tx, team ids.UUID) error {
	if s.leadForms == nil {
		return nil
	}
	forms, err := s.leadForms(ctx, tx, team)
	if err != nil || len(forms) == 0 {
		return err
	}
	return fmt.Errorf("%w: this team claims the new leads of the website form %s; give the form an owner or another team before archiving it",
		apperrors.ErrConflict, strings.Join(forms, ", "))
}
