// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package messengeraccounts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/authz"
)

// MemberAuthority reloads the member's role and seat before using stored credentials.
// An agent acting for the member gets the member's live grants and keeps its own
// passport scopes. The store decides which uses admit an agent at all. Grants
// are read under objects, the composition's RBAC vocabulary.
func MemberAuthority(objects identity.RbacObjects) func(context.Context, pgx.Tx) (context.Context, error) {
	return func(ctx context.Context, tx pgx.Tx) (context.Context, error) {
		member, ok := principal.Actor(ctx)
		if !ok || !member.HumanOrItsAgent() || member.UserID.IsZero() {
			return nil, apperrors.ErrPermissionDenied
		}
		rbac, seat, err := identity.HeldAuthorityTx(ctx, tx, objects, member.UserID)
		if err != nil {
			return nil, err
		}
		return principal.WithActor(ctx, authz.WithAuthority(member, rbac, seat)), nil
	}
}
