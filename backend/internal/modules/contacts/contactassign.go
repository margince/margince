// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ensureContactUpdateAuthority is the write gate in front of a contact edit. As
// ensureLeadUpdateAuthority does, it lets a patch of the owner alone reach a
// contact nobody owns. Without that, a colleague had to take the contact first
// to hand it on, and kept it whenever the second write was refused.
func ensureContactUpdateAuthority(ctx context.Context, tx pgx.Tx, id ids.ContactID, in UpdateContactInput) error {
	if in.OwnerID == nil {
		return auth.EnsureChangeable(ctx, tx, "contact", id.UUID)
	}
	if err := auth.Require(ctx, "contact", principal.ActionUpdate); err != nil {
		return err
	}
	unowned, err := holdForHandOut(ctx, tx, entityContact, id.UUID)
	if err != nil {
		return err
	}
	if !unowned || !ownershipOnlyContactUpdate(in) {
		return auth.EnsureChangeable(ctx, tx, "contact", id.UUID)
	}
	// Locked before the question, so the slower of two colleagues sees the
	// owner the faster one named.
	var current *ids.UUID
	if _, err := storekit.LockRowReading(ctx, tx, "contact", id.UUID, storekit.LiveOnly, "owner_id", &current); err != nil {
		return err
	}
	if current != nil {
		return auth.EnsureChangeable(ctx, tx, "contact", id.UUID)
	}
	return auth.EnsureAssignable(ctx, tx, "contact", id.UUID, in.OwnerID.UUID)
}

// ensureContactHandOn is EnsureOwnerHandOn, which also asks whether the first
// owner of a contact may work it.
func ensureContactHandOn(ctx context.Context, tx pgx.Tx, current *ids.UUID, next *ids.UserID) error {
	if err := auth.EnsureOwnerHandOn(ctx, tx, current, next); err != nil {
		return err
	}
	if next == nil || current != nil {
		return nil
	}
	return auth.EnsureAssigneeWorks(ctx, tx, "contact", next.UUID)
}

// holdForHandOut says whether nobody owns a row, and then holds colleagues'
// roles for the question who may get it. It locks no record, because the roles
// come first. So the caller asks for the owner again under the record's lock.
func holdForHandOut(ctx context.Context, tx pgx.Tx, table string, id ids.UUID) (unowned bool, err error) {
	err = tx.QueryRow(ctx, storekit.SQLf(`SELECT EXISTS (SELECT 1 FROM %s WHERE id = $1 AND owner_id IS NULL)`, table), id).Scan(&unowned)
	if err != nil || !unowned {
		return false, err
	}
	return true, auth.HoldAssigneeRoles(ctx, tx)
}

// ownershipOnlyContactUpdate answers whether a patch changes the owner and
// nothing else. A new field of UpdateContactInput joins this list.
func ownershipOnlyContactUpdate(in UpdateContactInput) bool {
	return len(in.Clear) == 0 && len(in.CustomFields) == 0 && len(in.ConvertLeadIDs) == 0 &&
		in.Visibility == nil && in.RelationshipMark == nil && in.GreetingRegister == nil && keepsContactCard(in)
}

// keepsContactCard says a patch names no detail of the contact themselves.
func keepsContactCard(in UpdateContactInput) bool {
	return in.FullName == nil && in.FirstName == nil && in.LastName == nil && in.Title == nil && in.Salutation == nil &&
		in.Social == nil && in.LinkedInURL == nil && in.Address == nil && in.Emails == nil && in.Phones == nil
}
