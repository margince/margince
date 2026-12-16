// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

// durationFloorAdded is the migration that added the activity duration floor
// unvalidated.
const durationFloorAdded = "1795744556"

// durationFloorValidated is the gated migration that validates it.
const durationFloorValidated = "1797417606"

// An installation upgrading from before the duration floor may hold a
// restricted activity with a negative duration, which the negative counts task
// may not write. Gated on the task alone, the VALIDATE fails that upgrade. The
// migration waits instead until the lift of the restriction clears the duration.
func TestTheDurationFloorWaitsOutARestrictedNegativeDuration(t *testing.T) {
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
	if _, err := dbmigrate.Up(ctx, conn, namespaceBeforeVersion(t, core, durationFloorAdded)); err != nil {
		t.Fatal(err)
	}
	const held, open = "0190a6b2-0000-7000-8000-000000000001", "0190a6b2-0000-7000-8000-000000000002"
	if _, err := conn.Exec(ctx, `INSERT INTO activity (id, kind, subject, occurred_at, duration_seconds, source, captured_by,
		  retention_class, retention_class_at, archived_at, restricted_at, restricted_reason, restricted_until)
		VALUES ($1, 'call', 'Contract call', now(), -60, 'manual', 'test',
		  'commercial_correspondence', now(), now(), now(), 'statutory retention', now() + interval '6 years'),
		  ($2, 'call', 'Intro call', now(), -30, 'manual', 'test', NULL, NULL, NULL, NULL, NULL, NULL)`, held, open); err != nil {
		t.Fatal(err)
	}

	_, err = upgradeAcrossBoots(t, conn, withoutAfterNoRow(t, core, durationFloorValidated), custom)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.ConstraintName != "activity_duration_not_negative" {
		t.Fatalf("an upgrade gated on the task alone = %v; want the VALIDATE to fail on the restricted row", err)
	}

	report, err := upgradeAcrossBoots(t, conn, core, custom)
	waits := slices.ContainsFunc(report.Deferred, func(d dbmigrate.Deferral) bool {
		return d.Version == durationFloorValidated && d.Rows != ""
	})
	if err != nil || !waits {
		t.Fatalf("an upgrade over a restricted negative duration = %+v, %v; want the floor deferred on its rows", report, err)
	}
	if durationFloorIsValid(t, conn) || storedDurationOf(t, conn, open) != nil {
		t.Fatal("want the floor NOT VALID while the restricted row waits, and the open row cleared by the task")
	}
	if d := storedDurationOf(t, conn, held); d == nil || *d != -60 {
		t.Fatalf("the restricted row's duration reads %v, want -60 kept as its restriction holds it", d)
	}

	if _, err := conn.Exec(ctx, `UPDATE activity SET restricted_at = NULL, restricted_reason = NULL,
		  restricted_until = NULL, body = NULL, raw = NULL, counterparty_email = NULL, source_author_name = NULL,
		  subject = 'Erased' WHERE id = $1`, held); err != nil {
		t.Fatalf("lifting the restriction: %v", err)
	}
	report, err = upgradeAcrossBoots(t, conn, core, custom)
	if err != nil || len(report.Deferred) != 0 || !durationFloorIsValid(t, conn) {
		t.Fatalf("the upgrade after the lift = %+v, %v; want the floor validated", report, err)
	}
}

// withoutAfterNoRow is core with the after-no-row line taken off one
// migration, so it waits for its data task alone.
func withoutAfterNoRow(t *testing.T, core dbmigrate.Namespace, version string) dbmigrate.Namespace {
	t.Helper()
	gatedOnTask := core
	gatedOnTask.Migrations = slices.Clone(core.Migrations)
	at := slices.IndexFunc(gatedOnTask.Migrations, func(m dbmigrate.Migration) bool { return m.Version == version })
	if at < 0 {
		t.Fatalf("no core migration carries version %s", version)
	}
	m := &gatedOnTask.Migrations[at]
	query, err := m.AfterNoRow()
	if err != nil || query == "" {
		t.Fatalf("%s names no after-no-row query (%v); this test proves nothing without one", version, err)
	}
	m.UpSQL = strings.Replace(m.UpSQL, dbmigrate.AfterNoRowMarker+" "+query+"\n", "", 1)
	return gatedOnTask
}

func durationFloorIsValid(t *testing.T, conn *pgx.Conn) bool {
	t.Helper()
	var valid bool
	if err := conn.QueryRow(context.Background(), `SELECT convalidated FROM pg_constraint
		WHERE conrelid = 'activity'::regclass AND conname = 'activity_duration_not_negative'`).Scan(&valid); err != nil {
		t.Fatal(err)
	}
	return valid
}

func storedDurationOf(t *testing.T, conn *pgx.Conn, id string) *int64 {
	t.Helper()
	var duration *int64
	if err := conn.QueryRow(context.Background(), `SELECT duration_seconds FROM activity WHERE id = $1`, id).Scan(&duration); err != nil {
		t.Fatal(err)
	}
	return duration
}
