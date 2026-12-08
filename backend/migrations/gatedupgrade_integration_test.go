// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/negativecounts"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/migrations"
)

// upgradeAcrossBoots upgrades a database that is not new as an installation
// does. The first migrate defers each migration that waits for a data task,
// the worker's engine finishes those tasks, and the next migrate applies them.
// The report adds both runs, and its Deferred is the second run's.
func upgradeAcrossBoots(t *testing.T, conn *pgx.Conn, nss ...dbmigrate.Namespace) (dbmigrate.UpReport, error) {
	t.Helper()
	ctx := context.Background()
	wired := slices.Clone(nss)
	for i := range wired {
		wired[i].DataTaskDone = datatask.Ledger(compose.DataTasks())
	}
	first, err := dbmigrate.UpWithReport(ctx, conn, wired...)
	if err != nil || len(first.Deferred) == 0 {
		return first, err
	}
	finishDataTasks(t, first.Deferred)
	second, err := dbmigrate.UpWithReport(ctx, conn, wired...)
	second.Applied += first.Applied
	second.Reconciled += first.Reconciled
	return second, err
}

// finishDataTasks runs the tasks the deferred migrations wait for through the
// real engine, which writes the ledger rows the migrator reads.
func finishDataTasks(t *testing.T, deferred []dbmigrate.Deferral) {
	t.Helper()
	ownerDSN, _ := dsns(t)
	ctx := principal.SystemActing(context.Background(), "system:migrations-test")
	pool, err := testdb.OwnPool(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	catalog := compose.DataTasks()
	var tasks []datatask.Task
	for _, d := range deferred {
		at := slices.IndexFunc(catalog, func(task datatask.Task) bool { return task.ID == d.Task })
		if at < 0 {
			t.Fatalf("%s waits for %s, which the catalog does not hold", d.Version, d.Task)
		}
		// Several migrations may wait for one task, and the engine takes each task once.
		if !slices.ContainsFunc(tasks, func(task datatask.Task) bool { return task.ID == d.Task }) {
			tasks = append(tasks, catalog[at])
		}
	}
	engine, err := datatask.New(pool, tasks, "test", func() time.Time { return clocktest.Now(t) },
		func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	for range 1000 {
		outcome, err := engine.Execute(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !outcome.More {
			return
		}
	}
	t.Fatal("the deferred migrations' data tasks did not finish in 1000 batches")
}

// nothingDone says a run applied, moved and deferred nothing.
func nothingDone(report dbmigrate.UpReport) bool {
	return report.Applied == 0 && report.Reconciled == 0 && len(report.Deferred) == 0
}

// An installation upgrading from before the ai_call token floors holds a
// negative count. The first migrate defers the floors' VALIDATE, the negative
// counts task raises the count, and the next migrate validates the floors.
func TestTheTokenFloorsWaitForTheNegativeCountsTask(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()
	core, err := migrations.Core()
	if err != nil {
		t.Fatal(err)
	}
	custom := customNamespace(t)
	if _, err := dbmigrate.Up(ctx, conn, namespaceBeforeVersion(t, core, tokenFloorsAdded)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(ctx, `INSERT INTO ai_call (task, logical_call_id, tokens_in, reasoning_tokens)
		VALUES ('probe', gen_random_uuid(), -3, -1)`); err != nil {
		t.Fatal(err)
	}

	wired := core
	wired.DataTaskDone = datatask.Ledger(compose.DataTasks())
	report, err := dbmigrate.UpWithReport(ctx, conn, wired, custom)
	floorsDeferred := slices.ContainsFunc(report.Deferred, func(d dbmigrate.Deferral) bool {
		return d.Version == tokenFloorsValidated && d.Task == negativecounts.DataTask().ID
	})
	if err != nil || !floorsDeferred {
		t.Fatalf("an upgrade before the task = %+v, %v; want the token floors deferred", report, err)
	}
	if left := unvalidatedTokenFloors(t, conn); left != 5 {
		t.Fatalf("%d ai_call floors are NOT VALID while their migration waits, want 5", left)
	}

	if _, err := upgradeAcrossBoots(t, conn, core, custom); err != nil {
		t.Fatal(err)
	}
	if left := unvalidatedTokenFloors(t, conn); left != 0 {
		t.Fatalf("%d ai_call floors are still NOT VALID once the task finished", left)
	}
	var negative int
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM ai_call WHERE tokens_in < 0 OR reasoning_tokens < 0`).Scan(&negative); err != nil || negative != 0 {
		t.Fatalf("%d negative ai_call rows after the task (%v)", negative, err)
	}
}

// tokenFloorsAdded is the migration that added the ai_call floors unvalidated.
const tokenFloorsAdded = "1795675788"

// tokenFloorsValidated is the gated migration that validates them.
const tokenFloorsValidated = "1796632306"

func unvalidatedTokenFloors(t *testing.T, conn *pgx.Conn) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(context.Background(), `SELECT count(*) FROM pg_constraint
		WHERE conrelid = 'ai_call'::regclass AND conname LIKE 'ai_call_%_not_negative' AND NOT convalidated`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
