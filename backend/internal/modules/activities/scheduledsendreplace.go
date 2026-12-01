// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// replaceScheduledTx cancels the scheduled message an edited copy replaces, in
// the transaction that accepts the copy.
//
// The fire locks the scheduled row before it releases it. If the fire commits
// first, the cancel finds a fired row and the copy is refused with 409. If the
// cancel commits first, the fire finds a cancelled row and sends nothing. The
// row is read as the caller's own, so another sender's message answers 404.
func (s *Store) replaceScheduledTx(ctx context.Context, tx pgx.Tx, id ids.UUID) error {
	if id.IsZero() {
		return nil
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	old, err := readScheduledSendTx(ctx, tx, id)
	if err != nil {
		return err
	}
	if old.Status != ScheduledStatusScheduled && old.Status != ScheduledStatusHeld {
		return apperrors.ErrVersionSkew
	}
	return s.CancelInTx(ctx, tx, id)
}
