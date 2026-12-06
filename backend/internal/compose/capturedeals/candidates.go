// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package capturedeals joins the deal and project facts the capture deal rule
// chooses a mail's deal by.
package capturedeals

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Candidates joins the open deals of the deals module to the delivery fact
// of the projects module.
func Candidates(open capture.OpenDeals) capture.DealCandidates {
	return candidates{open}
}

type candidates struct{ capture.OpenDeals }

// CompanyHasDeliveringProject answers from the projects module, which counts
// only projects the deciding seat may read. A company the seat cannot see has
// no delivery it can weigh.
func (candidates) CompanyHasDeliveringProject(ctx context.Context, tx pgx.Tx, companyID ids.UUID) (bool, error) {
	delivering, _, err := projects.CompanyDeliveryTx(ctx, tx, ids.From[ids.CompanyKind](companyID), false)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return false, nil
	}
	return delivering, err
}
