// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// Setting the installation's base language, for the tests that assert stored
// copy answers to it.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
)

// SetBaseLanguage seeds a single setting without the application registry.
func SetBaseLanguage(ctx context.Context, t *testing.T, pool *pgxpool.Pool, code string) {
	t.Helper()
	testworkspace.SetBaseLanguage(ctx, t, pool, code)
}
