// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind parity H3

package gates

// A migration that waits for a data task names a task the worker runs.
//
// The migrator defers such a file until the named task is done on the
// installation. A task the worker's catalog does not hold is never done. The
// file would wait for ever, and only migrate's refusal would say why.

import (
	"slices"
	"testing"

	"github.com/margince/margince/backend/migrations"
)

func TestEveryGatedMigrationNamesATaskTheWorkerRuns(t *testing.T) {
	t.Parallel()
	core, err := migrations.Core()
	if err != nil {
		t.Fatal(err)
	}
	custom, err := migrations.Custom()
	if err != nil {
		t.Fatal(err)
	}
	catalog := catalogTaskIDs()
	gated := 0
	for _, m := range append(core.Migrations, custom.Migrations...) {
		task, err := m.AfterDataTask()
		if err != nil {
			t.Fatal(err)
		}
		if task == "" {
			continue
		}
		gated++
		if !slices.Contains(catalog, task) {
			t.Errorf("%s_%s waits for data task %q, which the worker's catalog "+
				"(internal/compose/datataskengine.go) does not register, so it would never apply",
				m.Version, m.Name, task)
		}
	}
	// The ai_call token floors are the first gated migration.
	if gated < 1 || len(catalog) == 0 {
		t.Fatalf("judged %d gated migration(s) against %d task(s); this gate has stopped reading one side", gated, len(catalog))
	}
}
