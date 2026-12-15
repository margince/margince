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

// OwnerReadingAuthorityTx resolves the grants and seat a person holds, whatever
// their status. A derived reading of a record they own, such as a deal's
// standing, is computed with it. That reading belongs to the record, so an
// invited, suspended, deactivated or archived owner still gets one. Every reader's own
// access is checked again when the reading is shown.
//
// It never admits a call. Use EffectiveAuthorityTx for anything a person does.
// It answers ErrNotFound for an agent or for an id with no person behind it.
func (s *Service) OwnerReadingAuthorityTx(ctx context.Context, tx pgx.Tx, humanID ids.UUID) (authz.RBAC, principal.SeatType, error) {
	if err := HoldAuthorizationTx(ctx, tx); err != nil {
		return authz.RBAC{}, "", err
	}
	var seatType string
	err := tx.QueryRow(ctx,
		`SELECT seat_type FROM app_user WHERE id = $1 AND NOT is_agent FOR NO KEY UPDATE`, humanID).Scan(&seatType)
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.RBAC{}, "", apperrors.ErrNotFound
	}
	if err != nil {
		return authz.RBAC{}, "", err
	}
	return authorityIn(ctx, tx, s.rbac, humanID, seatType)
}
