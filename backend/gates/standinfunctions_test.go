// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H2

package gates

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
	"github.com/margince/margince/backend/internal/shared/kernel/threadverdict"
)

var updateStandInMigration = flag.Bool("update-standin-migration", false,
	"rewrite the migration that defines the stand-in functions from the renderer")

const standInMigration = "migrations/core/1797356923_a_stand_in_waits_for_every_try_of_a_thread_check.up.sql"

// TestTheStandInFunctionsAreTheMigrationsText holds the migration equal to the
// renderer, so a change to the predicate or its kinds fails until a new
// migration redefines the functions.
func TestTheStandInFunctionsAreTheMigrationsText(t *testing.T) {
	t.Parallel()
	want := threadverdict.StandInFunctionsSQL()
	path := filepath.FromSlash(standInMigration)
	if *updateStandInMigration {
		if err := os.WriteFile(path, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := gatekit.ReadFile(path)
	if err != nil {
		t.Fatalf("reading the migration: %v", err)
	}
	if string(got) != want {
		t.Fatalf("%s no longer matches threadverdict.StandInFunctionsSQL.\n"+
			"A shipped migration is never edited: add a new one that redefines the functions, and point this test at it.\n"+
			"For an unshipped one: cd backend && go test ./gates -run TheStandInFunctions -update-standin-migration", standInMigration)
	}
}
