// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatclarify

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// contactNames reads contacts with one member's own rights. The sweep names
// contacts with it, and the sink lists the ones a member chooses between.
type contactNames struct {
	db   *database.DB
	rbac identity.RbacObjects
}

// NewContactChoices is the sink's reader of the contacts a member chooses between.
func NewContactChoices(db *database.DB, rbac identity.RbacObjects) capture.ContactChoices {
	return contactNames{db: db, rbac: rbac}
}

// asMember is ctx acting as the member, false when they have left.
func (n contactNames) asMember(ctx context.Context, member ids.UUID) (context.Context, bool, error) {
	var reader principal.Principal
	var live bool
	if err := n.db.Tx(ctx, func(tx pgx.Tx) (err error) {
		reader, live, err = identity.MemberPrincipalTx(ctx, tx, n.rbac, member)
		return err
	}); err != nil || !live {
		return ctx, false, err
	}
	return principal.WithActor(ctx, reader), true, nil
}

// NameFor is empty when the member has left, may not read the contact, or the
// contact is gone.
func (n contactNames) NameFor(ctx context.Context, member, contact ids.UUID) (string, error) {
	ctx, live, err := n.asMember(ctx, member)
	if err != nil || !live {
		return "", err
	}
	labels, err := contacts.NewStore(n.db).ContactLabels(ctx, []ids.UUID{contact})
	if errors.Is(err, apperrors.ErrPermissionDenied) {
		return "", nil
	}
	return labels[contact], err
}

// Choices leaves out a contact the member may not read or that is gone, and a
// company they may not see.
func (n contactNames) Choices(ctx context.Context, member ids.UUID, want []ids.UUID) (map[ids.UUID]capture.ContactChoice, error) {
	ctx, live, err := n.asMember(ctx, member)
	if err != nil || !live {
		return nil, err
	}
	store := contacts.NewStore(n.db)
	out := map[ids.UUID]capture.ContactChoice{}
	for _, id := range want {
		c, err := store.GetContact(ctx, ids.From[ids.ContactKind](id), storekit.LiveOnly)
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		choice := capture.ContactChoice{Name: c.FullName}
		if c.Title != nil {
			choice.Title = *c.Title
		}
		if c.Employer != nil {
			choice.Company = c.Employer.CompanyName
		}
		out[id] = choice
	}
	return out, nil
}

// Namesakes is empty for a member who has left.
func (n contactNames) Namesakes(ctx context.Context, member ids.UUID, customer connector.ChannelIdentity, name string, limit int) ([]ids.UUID, error) {
	ctx, live, err := n.asMember(ctx, member)
	if err != nil || !live {
		return nil, err
	}
	found, err := contacts.NewStore(n.db).ChannelNamesakes(ctx, customer, name, limit)
	out := make([]ids.UUID, 0, len(found))
	for _, id := range found {
		out = append(out, id.UUID)
	}
	return out, err
}

// Chosen follows a merge to the contact that survived it.
func (n contactNames) Chosen(ctx context.Context, member, contact ids.UUID) (settled ids.UUID, editable bool, err error) {
	ctx, live, err := n.asMember(ctx, member)
	if err != nil || !live {
		return ids.Nil, false, err
	}
	err = n.db.Tx(ctx, func(tx pgx.Tx) error {
		var archived bool
		err := tx.QueryRow(ctx, `SELECT c.id, c.archived_at IS NOT NULL FROM contact c
			WHERE c.id = (SELECT coalesce(merged_into_id, id) FROM contact WHERE id = $1)`, contact).Scan(&settled, &archived)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && archived) {
			settled = ids.Nil
			return nil
		}
		if err != nil {
			return err
		}
		if visible, err := auth.VisibleTo(ctx, tx, "contact", settled); err != nil || !visible {
			settled = ids.Nil
			return err
		}
		editable = auth.Require(ctx, "contact", principal.ActionUpdate) == nil && auth.EnsureWritable(ctx, tx, "contact", settled) == nil
		return nil
	})
	return settled, editable, err
}
