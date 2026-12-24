// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatclarify

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// contactNames reads a contact's name with one member's own rights.
type contactNames struct {
	db   *database.DB
	rbac identity.RbacObjects
}

// NameFor answers false when the member has left, may not read the contact, or
// the contact is gone.
func (n contactNames) NameFor(ctx context.Context, member, contact ids.UUID) (string, bool, error) {
	var reader principal.Principal
	var live bool
	if err := n.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		reader, live, err = identity.MemberPrincipalTx(ctx, tx, n.rbac, member)
		return err
	}); err != nil || !live {
		return "", false, err
	}
	labels, err := contacts.NewStore(n.db).ContactLabels(principal.WithActor(ctx, reader), []ids.UUID{contact})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return "", false, nil
	}
	name, readable := labels[contact]
	return name, readable, err
}
