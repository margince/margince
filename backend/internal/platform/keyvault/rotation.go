// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package keyvault

import (
	"context"
	"errors"
	"log/slog"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Rotation is one credential replaced in a row's transaction: created is the
// sealed new credential, retired the one the row named before. Either is empty
// when the rotation did not get that far.
type Rotation struct {
	Created, Retired Ref
	// Lifecycle names the rotation in the cleanup log lines.
	Lifecycle string
}

// RotationOutcome is what Settle found the row naming after a rotation.
type RotationOutcome int

const (
	// RotationDropped means the row keeps the credential it named before.
	RotationDropped RotationOutcome = iota
	// RotationLanded means the row names the created credential.
	RotationLanded
	// RotationUnknown means the row could not be read, so nothing was destroyed.
	RotationUnknown
)

// Settle destroys what a rotation left unnamed once its transaction answered
// txErr, and reports what the row names now. The rotation's transaction must
// Retire r.Retired; a dropped created credential is discarded through inTx.
//
// A commit can land and still return an error, so named reads (FOR SHARE)
// which credential the row names, and the other one goes. When the read fails
// nothing goes: an orphaned blob is inert, a destroyed live one is not.
func Settle(
	ctx context.Context, v Vault, log *slog.Logger, ws ids.UUID, r Rotation, txErr error,
	inTx TxRunner, named func(context.Context) (Ref, error),
) (RotationOutcome, error) {
	if txErr == nil {
		// With nothing created, the row still names the retired credential.
		if r.Created == "" {
			return RotationDropped, nil
		}
		DeleteDetached(ctx, v, log, ws, r.Retired, r.Lifecycle)
		return RotationLanded, nil
	}
	if r.Created == "" {
		return RotationDropped, txErr
	}
	current, err := named(ctx)
	if err != nil {
		log.ErrorContext(ctx, "keyvault: a credential rotation's outcome could not be read, so no credential was destroyed; the unnamed blob needs cleanup",
			"lifecycle", r.Lifecycle, "workspace", ws.String(), "created_ref", string(r.Created), "retired_ref", string(r.Retired), "err", err)
		return RotationUnknown, errors.Join(txErr, err)
	}
	if current == r.Created {
		log.WarnContext(ctx, "keyvault: a credential rotation's commit reported an error but the row names the new credential",
			"lifecycle", r.Lifecycle, "workspace", ws.String(), "err", txErr)
		DeleteDetached(ctx, v, log, ws, r.Retired, r.Lifecycle)
		return RotationLanded, nil
	}
	Discard(ctx, nil, inTx, v, log, ws, r.Lifecycle+" rollback", r.Created)
	return RotationDropped, txErr
}
