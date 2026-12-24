// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// A link minted for another member is redeemed days after the ceiling was
// checked, so redemption asks again. The issuer travels inside the token, whose
// whole string is what the row hashes, so it cannot be swapped or stripped.

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// issuerSeparator is outside the base64url alphabet the random part uses.
const issuerSeparator = "."

// mintIssuedLinkToken is mintSessionToken for a link issuer hands to someone else.
func mintIssuedLinkToken(issuer ids.UserID) (raw, hash string, err error) {
	raw, _, err = mintSessionToken()
	if err != nil {
		return "", "", err
	}
	raw += issuerSeparator + issuer.String()
	return raw, hashToken(raw), nil
}

// refuseUnlessIssuerStillOutranks answers ErrNotFound, the neutral refusal of a
// dead link, when the token's issuer could no longer mint it. That means gone,
// without the member-administration grant, or below what the target now holds. A
// token that names no issuer passes.
func (s *Service) refuseUnlessIssuerStillOutranks(ctx context.Context, tx pgx.Tx, rawToken string, target ids.UserID) error {
	_, named, ok := strings.Cut(rawToken, issuerSeparator)
	if !ok {
		return nil
	}
	issuerID, err := ids.Parse(named)
	if err != nil {
		return apperrors.ErrNotFound
	}
	issuer := Identity{UserID: ids.From[ids.UserKind](issuerID)}
	err = tx.QueryRow(ctx,
		`SELECT seat_type FROM app_user WHERE id = $1 AND `+LiveMemberSQL(""),
		issuer.UserID).Scan(&issuer.SeatType)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	if err != nil {
		return err
	}
	issuer.Roles, issuer.Teams, issuer.Permissions, err = loadGrants(ctx, tx, s.rbac, issuer.UserID)
	if err != nil {
		return err
	}
	grant := issuer.Permissions.Objects[objectUserAdmin]
	if !principal.SeatType(issuer.SeatType).CanMutate() || (!grant.Create && !grant.Update) {
		return apperrors.ErrNotFound
	}
	err = refuseUnlessCallerOutranksTarget(ctx, tx, s.rbac, issuer, target, reachTakeover)
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return apperrors.ErrNotFound
	}
	return err
}
