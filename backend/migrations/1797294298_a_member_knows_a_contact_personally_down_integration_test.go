// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

// A full rollback of the known-personally pair ends on the checks the table had
// before. They must be validated, because an unvalidated check does not guard
// the rows that were already there.
func TestTheKnownPersonallyDownLeavesTheOldChecksValidated(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()
	core, err := migrations.CoreHistory()
	if err != nil {
		t.Fatalf("loading core: %v", err)
	}
	through := namespaceThroughVersion(t, core, "1797294299")
	if _, err := dbmigrate.Up(ctx, conn, through); err != nil {
		t.Fatalf("up: %v", err)
	}
	if _, err := dbmigrate.Down(ctx, conn, through, 2); err != nil {
		t.Fatalf("down: %v", err)
	}
	rows, err := conn.Query(ctx, `SELECT conname, convalidated FROM pg_constraint
		WHERE conrelid = 'consent_qualifying_event'::regclass
		  AND conname IN ('consent_qualifying_event_kind_check', 'consent_qualifying_event_evidence')`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := 0
	for rows.Next() {
		var name string
		var validated bool
		if err := rows.Scan(&name, &validated); err != nil {
			t.Fatal(err)
		}
		seen++
		if !validated {
			t.Errorf("%s is left NOT VALID after the rollback", name)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if seen != 2 {
		t.Errorf("found %d of the two checks after the rollback", seen)
	}
}
