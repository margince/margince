// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// LockContactOwnerTx locks a live contact and reads its owner, nil when it has
// none. It reports false for a contact that is gone or archived.
func (s *Store) LockContactOwnerTx(ctx context.Context, tx pgx.Tx, id ids.UUID) (*ids.UUID, bool, error) {
	if err := auth.Require(ctx, entityContact, principal.ActionRead); err != nil {
		return nil, false, err
	}
	var owner *ids.UUID
	_, err := storekit.LockRowReading(ctx, tx, entityContact, id, storekit.LiveOnly, "owner_id", &owner)
	if errors.Is(err, apperrors.ErrNotFound) {
		return nil, false, nil
	}
	return owner, err == nil, err
}

// OwnUnownedContactTx makes owner the owner of a live contact that has none.
// A business account's conversation plan takes this step for a customer it
// hands out. A contact someone owns keeps its owner, and the call reports false.
func (s *Store) OwnUnownedContactTx(ctx context.Context, tx pgx.Tx, id, owner ids.UUID) (bool, error) {
	if err := auth.Require(ctx, entityContact, principal.ActionUpdate); err != nil {
		return false, err
	}
	if err := auth.EnsureWritableLive(ctx, tx, entityContact, id); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE contact SET owner_id = $2 WHERE id = $1 AND owner_id IS NULL AND archived_at IS NULL`, id, owner)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	auditID, err := storekit.Audit(ctx, tx, "assign", entityContact, id, map[string]any{filterOwnerID: nil}, map[string]any{filterOwnerID: owner})
	if err != nil {
		return false, err
	}
	if err := s.followShareOwnerTx(ctx, tx, entityContact, id, nil, &owner); err != nil {
		return false, err
	}
	return true, emitOwnerChanged(ctx, tx, auditID, entityContact, id, owner)
}
