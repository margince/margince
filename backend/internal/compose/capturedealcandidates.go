// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// CaptureDealCandidates joins the open deals of the deals module to the
// delivery fact of the projects module, for the capture deal rule.
func CaptureDealCandidates(open capture.OpenDeals) capture.DealCandidates {
	return captureDealCandidates{open}
}

type captureDealCandidates struct{ capture.OpenDeals }

// CompanyHasDeliveringProject answers from the projects module.
func (captureDealCandidates) CompanyHasDeliveringProject(ctx context.Context, tx pgx.Tx, companyID ids.UUID) (bool, error) {
	return projects.CompanyHasDeliveringProjectTx(ctx, tx, companyID)
}
