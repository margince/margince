// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dbmigrate_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// gatedFixture is a namespace of four migrations over one scratch table. They
// make the table, add its unvalidated floor and validate it after a data task.
// The fourth makes a later table, to show versions above a deferred one apply.
type gatedFixture struct {
	ctx  context.Context
	conn *pgx.Conn
	pool *pgxpool.Pool
	ns   dbmigrate.Namespace
	task datatask.Task
}

func newGatedFixture(t *testing.T, name string) gatedFixture {
	t.Helper()
	dsn := testdb.New(t).OwnerDSN
	ctx := principal.SystemActing(t.Context(), "system:dbmigrate-test")
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := conn.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if err := testdb.EnsureSchema(ctx, conn); err != nil {
		t.Fatal(err)
	}
	pool, err := testdb.OwnPool(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	task := floorTask(name)
	f := gatedFixture{ctx: ctx, conn: conn, pool: pool, task: task, ns: dbmigrate.Namespace{
		Name: name,
		Migrations: []dbmigrate.Migration{
			{Version: "0001", Name: "table", UpSQL: "CREATE TABLE " + name + " (n int, held bool NOT NULL DEFAULT false);", DownSQL: "DROP TABLE " + name + ";"},
			{
				Version: "0002", Name: "floor",
				UpSQL:   "ALTER TABLE " + name + " ADD CONSTRAINT " + name + "_floor CHECK (n >= 0) NOT VALID;",
				DownSQL: "ALTER TABLE " + name + " DROP CONSTRAINT " + name + "_floor;",
			},
			{
				Version: "0003", Name: "floor_validated",
				UpSQL:   dbmigrate.AfterDataTaskMarker + " " + task.ID + "\nALTER TABLE " + name + " VALIDATE CONSTRAINT " + name + "_floor;",
				DownSQL: "SELECT 1;",
			},
			{Version: "0004", Name: "later", UpSQL: "CREATE TABLE " + name + "_later ();", DownSQL: "DROP TABLE " + name + "_later;"},
		},
		DataTaskDone: func(ctx context.Context, q dbmigrate.Querier, id string) (bool, error) {
			if id != task.ID {
				return false, fmt.Errorf("unexpected task %s", id)
			}
			return datatask.Finished(ctx, q, task)
		},
	}}
	t.Cleanup(func() {
		for _, statement := range []string{
			"DROP TABLE IF EXISTS " + name + ", " + name + "_later, schema_migrations_" + name,
			"DELETE FROM data_task_run WHERE task_id = '" + task.ID + "'",
		} {
			if _, err := conn.Exec(context.Background(), statement); err != nil {
				t.Error(err)
			}
		}
	})
	return f
}

// floorTask raises the scratch table's negative rows to zero, as the negative
// counts task does for ai_call. It passes a held row, as that task passes a
// restricted activity.
func floorTask(table string) datatask.Task {
	return datatask.Task{ID: "core/1_" + table, Version: 1, Title: "Raise negative probes", Steps: []datatask.Step{{
		Name: "raise", Limit: 100, MinLimit: 1,
		Audit:    datatask.AuditPolicy{Reason: "a scratch table of this test"},
		Estimate: func(context.Context, datatask.Querier, int64) (int64, bool, error) { return 0, false, nil },
		Batch: func(ctx context.Context, tx pgx.Tx, _ datatask.BatchIn) (datatask.BatchOut, error) {
			tag, err := tx.Exec(ctx, "UPDATE "+table+" SET n = 0 WHERE n < 0 AND NOT held")
			changed := int(tag.RowsAffected())
			return datatask.BatchOut{Done: true, Scanned: changed, Changed: changed}, err
		},
	}}}
}

// finishTask runs the fixture's task to the end through the real engine, which
// writes the ledger rows the migrator then reads.
func (f gatedFixture) finishTask(t *testing.T) {
	t.Helper()
	engine, err := datatask.New(f.pool, []datatask.Task{f.task}, "test", func() time.Time { return clocktest.Now(t) },
		func(context.Context, pgx.Tx, datatask.Progress) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := engine.Seed(f.ctx); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		outcome, err := engine.Execute(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !outcome.More {
			return
		}
	}
	t.Fatal("the data task did not finish in ten batches")
}

func (f gatedFixture) up(t *testing.T, through int) dbmigrate.UpReport {
	t.Helper()
	ns := f.ns
	ns.Migrations = ns.Migrations[:through]
	report, err := dbmigrate.UpWithReport(f.ctx, f.conn, ns)
	if err != nil {
		t.Fatalf("Up through %d: %v", through, err)
	}
	return report
}

func (f gatedFixture) applied(t *testing.T) []string {
	t.Helper()
	rows, err := f.conn.Query(f.ctx, "SELECT version FROM schema_migrations_"+f.ns.Name+" ORDER BY version")
	if err != nil {
		t.Fatal(err)
	}
	versions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

func (f gatedFixture) floorValidated(t *testing.T) bool {
	t.Helper()
	var validated bool
	if err := f.conn.QueryRow(f.ctx, "SELECT convalidated FROM pg_constraint WHERE conname = $1",
		f.ns.Name+"_floor").Scan(&validated); err != nil {
		t.Fatal(err)
	}
	return validated
}

// An upgrade whose data task has not finished defers the gated migration and
// applies the rest. It stays ready, and the run after the task applies it.
func TestAGatedMigrationWaitsForItsDataTaskAndThenApplies(t *testing.T) {
	t.Parallel()
	f := newGatedFixture(t, "gated_upgrade_probe")
	f.up(t, 1)
	if _, err := f.conn.Exec(f.ctx, "INSERT INTO "+f.ns.Name+" (n) VALUES (-1), (4)"); err != nil {
		t.Fatal(err)
	}

	for run := range 2 {
		report := f.up(t, len(f.ns.Migrations))
		want := dbmigrate.Deferral{Namespace: f.ns.Name, Version: "0003", Name: "floor_validated", Task: f.task.ID}
		if !slices.Equal(report.Deferred, []dbmigrate.Deferral{want}) {
			t.Fatalf("run %d deferred %+v, want %+v", run, report.Deferred, want)
		}
	}
	if got := f.applied(t); !slices.Equal(got, []string{"0001", "0002", "0004"}) {
		t.Fatalf("applied %v; the versions around the deferred one must still apply", got)
	}
	if f.floorValidated(t) {
		t.Fatal("the floor was validated before its data task ran")
	}
	short, err := dbmigrate.Pending(f.ctx, f.pool, f.ns)
	if err != nil || len(short) != 0 {
		t.Fatalf("Pending = %+v, %v; a deferred migration must not hold the worker that runs its task", short, err)
	}

	f.finishTask(t)
	report := f.up(t, len(f.ns.Migrations))
	if report.Applied != 1 || len(report.Deferred) != 0 {
		t.Fatalf("the run after the task = %+v, want the deferred migration applied", report)
	}
	if got := f.applied(t); !slices.Equal(got, []string{"0001", "0002", "0003", "0004"}) {
		t.Fatalf("applied %v after the task finished", got)
	}
	if !f.floorValidated(t) {
		t.Fatal("the floor is still NOT VALID after its migration applied")
	}
}

// A namespace built from nothing holds only rows its own migrations wrote. So
// the gated migration applies in the same run, though no task ran.
func TestAFreshNamespaceAppliesItsGatedMigrationAtOnce(t *testing.T) {
	t.Parallel()
	f := newGatedFixture(t, "gated_fresh_probe")
	report := f.up(t, len(f.ns.Migrations))
	if report.Applied != 4 || len(report.Deferred) != 0 {
		t.Fatalf("a fresh run = %+v, want all four applied", report)
	}
	if !f.floorValidated(t) {
		t.Fatal("a fresh installation was left with the floor NOT VALID")
	}
}

// A migrator given no ledger reader cannot know the task finished, so it
// defers rather than validate against rows nobody corrected.
func TestAMigratorWithoutTheLedgerDefers(t *testing.T) {
	t.Parallel()
	f := newGatedFixture(t, "gated_unwired_probe")
	f.up(t, 2)
	f.finishTask(t)
	f.ns.DataTaskDone = nil
	if report := f.up(t, len(f.ns.Migrations)); len(report.Deferred) != 1 || report.Applied != 1 {
		t.Fatalf("an unwired run = %+v, want the gated migration deferred and the later one applied", report)
	}
}

// A held row the task passes keeps its negative value, so a VALIDATE gated on
// the task alone fails the upgrade. The after-no-row query defers the file
// instead, until the row leaves.
func TestAGatedMigrationWaitsOutTheRowsItsTaskPasses(t *testing.T) {
	t.Parallel()
	f := newGatedFixture(t, "gated_held_probe")
	f.up(t, 1)
	if _, err := f.conn.Exec(f.ctx, "INSERT INTO "+f.ns.Name+" (n, held) VALUES (-1, false), (-2, true)"); err != nil {
		t.Fatal(err)
	}
	f.finishTask(t)
	if _, err := dbmigrate.UpWithReport(f.ctx, f.conn, f.ns); err == nil {
		t.Fatal("the task-gated VALIDATE passed over a held negative row; this test no longer shows why the query is needed")
	}

	query := "SELECT 1 FROM " + f.ns.Name + " WHERE n < 0"
	f.ns.Migrations[2].UpSQL = dbmigrate.AfterNoRowMarker + " " + query + "\n" + f.ns.Migrations[2].UpSQL
	report := f.up(t, len(f.ns.Migrations))
	want := dbmigrate.Deferral{Namespace: f.ns.Name, Version: "0003", Name: "floor_validated", Task: f.task.ID, Rows: query}
	if !slices.Equal(report.Deferred, []dbmigrate.Deferral{want}) || f.floorValidated(t) {
		t.Fatalf("a run over a held row deferred %+v, want %+v and the floor NOT VALID", report.Deferred, want)
	}
	if short, err := dbmigrate.Pending(f.ctx, f.pool, f.ns); err != nil || len(short) != 0 {
		t.Fatalf("Pending = %+v, %v; a migration waiting out rows must not hold the worker", short, err)
	}

	if _, err := f.conn.Exec(f.ctx, "UPDATE "+f.ns.Name+" SET n = 0, held = false WHERE held"); err != nil {
		t.Fatal(err)
	}
	if report := f.up(t, len(f.ns.Migrations)); report.Applied != 1 || len(report.Deferred) != 0 || !f.floorValidated(t) {
		t.Fatalf("the run after the held row left = %+v, want the floor validated", report)
	}
}
