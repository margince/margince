// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package settings

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// admitChange refuses a write that moves a setting's value: for a stale
// session on a sign-in rule or sealed secret, or for a frozen setting.
//
// Asked only for a REAL change. Re-asserting the value a setting already holds
// is a no-op, even when it writes the missing row. Refusing it would fail an
// idempotent PATCH for a caller who changes something else.
func admitChange(ctx context.Context, tx pgx.Tx, def Definition) error {
	if err := RequireRecentSignInFor(ctx, def); err != nil {
		return err
	}
	frozen, why, err := def.Frozen(ctx, tx)
	if err != nil {
		return fmt.Errorf("settings: probing %s: %w", def.Key(), err)
	}
	if frozen {
		return FrozenValue{Setting: def.Key(), Freeze: why}
	}
	return nil
}

// RequireRecentSignInFor asks a stale browser session to sign in again before
// it changes a sign-in rule or seals a secret.
func RequireRecentSignInFor(ctx context.Context, def Definition) error {
	if !def.SignInRule() && !def.SecretReference() {
		return nil
	}
	return auth.RequireRecentSignIn(ctx)
}
