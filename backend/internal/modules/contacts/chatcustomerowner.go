// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// OwnUnownedContactTx makes owner the owner of a live contact that has none.
// A business account's conversation plan takes this step for a customer it
// hands out. A contact someone owns keeps its owner, and the call reports false.
func (s *Store) OwnUnownedContactTx(ctx context.Context, tx pgx.Tx, id, owner ids.UUID) (bool, error) {
	if _, err := storekit.LockRow(ctx, tx, entityContact, id, storekit.LiveOnly); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE contact SET owner_id = $2 WHERE id = $1 AND owner_id IS NULL`, id, owner)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	auditID, err := storekit.Audit(ctx, tx, "assign", entityContact, id, map[string]any{"owner_id": nil}, map[string]any{"owner_id": owner})
	if err != nil {
		return false, err
	}
	if err := s.followShareOwnerTx(ctx, tx, entityContact, id, nil, &owner); err != nil {
		return false, err
	}
	return true, emitOwnerChanged(ctx, tx, auditID, entityContact, id, owner)
}
