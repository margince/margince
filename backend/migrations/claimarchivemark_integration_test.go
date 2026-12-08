// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/migrations"
)

// claimIndexesWiden is the first migration that stops reading the claim mark.
const claimIndexesWiden = "1796663682"

// The claim evidence key and the mark's drop wait for the task that deletes
// the archived duplicates.
var claimMarkGated = []string{"1796663683", "1796663684"}

// An installation upgrading with an archived duplicate claim keeps the mark
// and the partial evidence index until the task has deleted the duplicate.
// The next migrate builds the full evidence key and drops the mark, and the
// task then finds nothing to do on the schema without it.
func TestTheClaimMarkGoesOnlyAfterTheArchivedDuplicatesAreDeleted(t *testing.T) {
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
	task := claimMarkTask(t, core)
	if _, err := dbmigrate.Up(ctx, conn, namespaceBeforeVersion(t, core, claimIndexesWiden), custom); err != nil {
		t.Fatal(err)
	}
	kept, archived := seedArchivedClaimPair(t, conn)

	wired := core
	wired.DataTaskDone = datatask.Ledger(compose.DataTasks())
	first, err := dbmigrate.UpWithReport(ctx, conn, wired, custom)
	if err != nil {
		t.Fatal(err)
	}
	var deferred []string
	for _, d := range first.Deferred {
		if d.Task == task {
			deferred = append(deferred, d.Version)
		}
	}
	if !slices.Equal(deferred, claimMarkGated) || !claimMarkPresent(t, conn) {
		t.Fatalf("before the task the upgrade deferred %v and kept the mark: %v; want %v deferred and the mark kept",
			deferred, claimMarkPresent(t, conn), claimMarkGated)
	}

	finishDataTasks(t, first.Deferred)
	if n := countRows(t, conn, `SELECT count(*) FROM conversation_claim WHERE id::text = ANY($1)`, []string{kept, archived}); n != 1 {
		t.Fatalf("%d of the pair remain after the task, want the kept claim alone", n)
	}
	if n := countRows(t, conn, `SELECT count(*) FROM audit_log WHERE after->>'claim_id' = $1
		AND (after->>'claim_erased')::boolean`, archived); n != 1 {
		t.Fatalf("%d audit rows record the deleted duplicate, want 1", n)
	}

	if _, err := dbmigrate.UpWithReport(ctx, conn, wired, custom); err != nil {
		t.Fatal(err)
	}
	if claimMarkPresent(t, conn) {
		t.Fatal("the mark is still there once the task finished")
	}
	if n := countRows(t, conn, `SELECT count(*) FROM pg_index
		WHERE indexrelid = 'conversation_claim_evidence_key'::regclass AND indisunique AND indisvalid AND indpred IS NULL`); n != 1 {
		t.Fatal("conversation_claim_evidence_key is not a valid unique index over every claim")
	}
	assertTaskIdleWithoutMark(t, task)
}

func seedArchivedClaimPair(t *testing.T, conn *pgx.Conn) (kept, archived string) {
	t.Helper()
	err := conn.QueryRow(context.Background(), `
		WITH customer AS (
		  INSERT INTO contact (full_name, source, captured_by) VALUES ('Upgraded customer', 'manual', 'human:test') RETURNING id),
		message AS (
		  INSERT INTO activity (kind, subject, source, captured_by, occurred_at)
		  VALUES ('email', 'Upgraded customer', 'manual', 'human:test', now()) RETURNING id),
		pair AS (
		  INSERT INTO conversation_claim (contact_id, kind, body, source_activity_id, source_quote,
		         evidence_fingerprint, source, captured_by, status, archived_at)
		  SELECT customer.id, 'commitment_ours', 'send it', message.id, 'we will send it', 'quote', 'manual',
		         'human:test', twin.status, twin.archived_at
		    FROM customer, message, (VALUES ('done', NULL::timestamptz), ('open', now())) AS twin(status, archived_at)
		  RETURNING id, archived_at IS NOT NULL AS is_archived)
		SELECT (SELECT id::text FROM pair WHERE NOT is_archived), (SELECT id::text FROM pair WHERE is_archived)`).
		Scan(&kept, &archived)
	if err != nil {
		t.Fatalf("seeding a kept claim and its archived duplicate: %v", err)
	}
	return kept, archived
}

// assertTaskIdleWithoutMark runs the task's estimate and a batch on the schema
// without the mark, as an installation built after the drop runs them.
func assertTaskIdleWithoutMark(t *testing.T, task string) {
	t.Helper()
	ownerDSN, _ := dsns(t)
	ctx := principal.SystemActing(context.Background(), "system:migrations-test")
	conn := connect(t, ownerDSN)
	catalog := compose.DataTasks()
	at := slices.IndexFunc(catalog, func(held datatask.Task) bool { return held.ID == task })
	if at < 0 {
		t.Fatalf("the worker's catalog does not hold %s", task)
	}
	step := catalog[at].Steps[0]
	if err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		count, _, err := step.Estimate(ctx, tx, 10)
		if err != nil || count != 0 {
			t.Errorf("the estimate without the mark reads %d (%v), want 0", count, err)
		}
		out, err := step.Batch(ctx, tx, datatask.BatchIn{Limit: step.Limit})
		if err != nil || !out.Done || out.Changed != 0 {
			t.Errorf("a batch without the mark answers %+v (%v), want done with no change", out, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func claimMarkPresent(t *testing.T, conn *pgx.Conn) bool {
	t.Helper()
	return countRows(t, conn, `SELECT count(*) FROM pg_attribute
		WHERE attrelid = 'conversation_claim'::regclass AND attname = 'archived_at' AND NOT attisdropped`) == 1
}

func countRows(t *testing.T, conn *pgx.Conn, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("counting: %v", err)
	}
	return n
}

// claimMarkTask is the data task the first gated claim migration names.
func claimMarkTask(t *testing.T, core dbmigrate.Namespace) string {
	t.Helper()
	at := slices.IndexFunc(core.Migrations, func(m dbmigrate.Migration) bool { return m.Version == claimMarkGated[0] })
	if at < 0 {
		t.Fatalf("no core migration has version %s", claimMarkGated[0])
	}
	task, err := core.Migrations[at].AfterDataTask()
	if err != nil || task == "" {
		t.Fatalf("migration %s waits for no data task (%v)", claimMarkGated[0], err)
	}
	return task
}
