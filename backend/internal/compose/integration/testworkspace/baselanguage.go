// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

// Setting the installation's base language, for the tests that assert stored
// copy answers to it.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
)

// SetBaseLanguage deletes the old setting first because SeedTx only writes missing values.
func SetBaseLanguage(ctx context.Context, t *testing.T, pool *pgxpool.Pool, code string) {
	t.Helper()
	if err := database.WithTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`DELETE FROM setting WHERE key = $1`, identity.BaseLanguage.Key()); err != nil {
			return err
		}
		stored, err := config.SeedTx(ctx, tx, nil, identity.BaseLanguage, code)
		if err != nil {
			return err
		}
		if !stored {
			t.Fatalf("the base language %q was discarded rather than stored, "+
				"so the test below would judge the previous value", code)
		}
		return nil
	}); err != nil {
		t.Fatalf("setting the base language to %q: %v", code, err)
	}
}
