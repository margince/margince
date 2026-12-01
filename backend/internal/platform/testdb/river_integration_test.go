// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testdb

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// A test's copy holds River from the template, so the probe rides the shared
// owner session and opens no owner pool.
func TestEnsureRiverSchemaOpensNoOwnerPoolOnACopyThatHoldsRiver(t *testing.T) {
	t.Parallel()
	migrated := false
	if err := EnsureRiverSchema(t, func(context.Context, *pgxpool.Pool) (int, error) {
		migrated = true
		return 0, nil
	}); err != nil {
		t.Fatal(err)
	}
	if migrated {
		t.Fatal("the copy lacked River's schema, so the template was not migrated with it")
	}
	poolsMu.Lock()
	_, opened := pools[For(t).OwnerDSN]
	poolsMu.Unlock()
	if opened {
		t.Fatal("the probe opened an owner pool on a copy that holds River")
	}
}
