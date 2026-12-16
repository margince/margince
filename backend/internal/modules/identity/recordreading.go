// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

// OwnerReadingAuthorityTx resolves a member's grants and seat whatever their
// status. A deal's standing is computed with it, so an invited or departed
// owner's deal still gets one. Each reader's access is checked when it is shown.
// It never admits a call, so like HeldAuthorityTx it takes no row lock: the
// authorization lock holds every seat change off until commit. It answers
// ErrNotFound for an agent or an id with no member behind it.
func (s *Service) OwnerReadingAuthorityTx(ctx context.Context, tx pgx.Tx, humanID ids.UUID) (authz.RBAC, principal.SeatType, error) {
	if err := HoldAuthorizationTx(ctx, tx); err != nil {
		return authz.RBAC{}, "", err
	}
	var seatType string
	err := tx.QueryRow(ctx,
		`SELECT seat_type FROM app_user WHERE id = $1 AND NOT is_agent`, humanID).Scan(&seatType)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.RBAC{}, "", apperrors.ErrNotFound
	}
	if err != nil {
		return authz.RBAC{}, "", err
	}
	return authorityIn(ctx, tx, s.rbac, humanID, seatType)
}
