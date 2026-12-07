// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	"github.com/margince/margince/backend/migrations"
)

const (
	installationCompany   = "1795876094"
	workspaceTableDropped = "20261128212000"
)

const (
	liveCompany     = "00000000-0000-7000-8000-000000000002"
	archivedCompany = "00000000-0000-7000-8000-000000000001"
)

// migrateToBeforeInstallationCompany builds a database one core migration
// before the one that names the company. The custom migrations that reference
// the workspace table are applied already, as on a running install.
func migrateToBeforeInstallationCompany(t *testing.T) (context.Context, *pgx.Conn, dbmigrate.Namespace) {
	t.Helper()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()
	core, err := migrations.Core()
	if err != nil {
		t.Fatalf("loading core: %v", err)
	}
	if _, err := dbmigrate.Up(ctx, conn, namespaceBeforeVersion(t, core, installationCompany)); err != nil {
		t.Fatalf("up to the migration before: %v", err)
	}
	customBefore := namespaceBeforeVersion(t, customNamespace(t), workspaceTableDropped)
	if _, err := dbmigrate.Up(ctx, conn, customBefore); err != nil {
		t.Fatalf("applying the custom migrations before the drop: %v", err)
	}
	return ctx, conn, namespaceThroughVersion(t, core, installationCompany)
}

func namespaceBeforeVersion(t *testing.T, ns dbmigrate.Namespace, version string) dbmigrate.Namespace {
	t.Helper()
	for i, m := range ns.Migrations {
		if m.Version == version {
			return dbmigrate.Namespace{Name: ns.Name, Migrations: ns.Migrations[:i]}
		}
	}
	t.Fatalf("no %s migration carries version %s", ns.Name, version)
	return dbmigrate.Namespace{}
}

func seedArchivedAndLiveCompany(ctx context.Context, t *testing.T, conn *pgx.Conn) {
	t.Helper()
	for _, seed := range []string{
		`INSERT INTO workspace (id, created_at, archived_at) VALUES
		 ('` + archivedCompany + `', '2025-01-02T03:04:05Z', '2025-06-01T00:00:00Z')`,
		`INSERT INTO workspace (id, created_at) VALUES ('` + liveCompany + `', '2025-06-01T00:00:00Z')`,
	} {
		if _, err := conn.Exec(ctx, seed); err != nil {
			t.Fatalf("seeding %s: %v", seed, err)
		}
	}
}

// The live company's id becomes the installation_company key, unchanged, and
// the workspace table goes. A rollback gives the table back from the keys: the
// live row with its id, and one archived row per archived predecessor.
func TestTheCompanyIdMovesIntoInstallationStateAndTheTableGoes(t *testing.T) {
	t.Parallel()
	ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
	seedArchivedAndLiveCompany(ctx, t, conn)
	// The earlier migration that copied the stored-key id ran on an empty
	// database, so this one must also write what that left out.
	if _, err := dbmigrate.Up(ctx, conn, throughCore); err != nil {
		t.Fatalf("migrating core up: %v", err)
	}
	company := `SELECT value->>'id' FROM installation_state WHERE key = 'installation_company'`
	if got := scalar(t, conn, company); got != liveCompany {
		t.Errorf("the company key is %s, want the live workspace's id %s", got, liveCompany)
	}
	if got := scalar(t, conn, `SELECT value->>'id' FROM installation_state WHERE key = 'stored_key_workspace'`); got != liveCompany {
		t.Errorf("the stored-key id is %s, want %s", got, liveCompany)
	}
	if got := scalar(t, conn, `SELECT value->>'archived_companies' FROM installation_state WHERE key = 'archived_predecessor'`); got != "1" {
		t.Errorf("the archived count is %s, want 1", got)
	}

	custom := customNamespace(t)
	if _, err := dbmigrate.Up(ctx, conn, custom); err != nil {
		t.Fatalf("migrating custom up: %v", err)
	}
	if got := scalar(t, conn, `SELECT coalesce(to_regclass('public.workspace')::text, 'gone')`); got != "gone" {
		t.Fatalf("the workspace table is %s after the drop, want gone", got)
	}

	if _, err := dbmigrate.Down(ctx, conn, custom, 1); err != nil {
		t.Fatalf("rolling the drop back: %v", err)
	}
	rows := `SELECT id::text || '|' || extract(epoch FROM created_at)::bigint || '|' || coalesce(extract(epoch FROM archived_at)::bigint::text, '-')
	           FROM workspace ORDER BY created_at, id`
	if got := scalar(t, conn, `SELECT string_agg(r, ',') FROM (`+rows+`) q(r)`); got != archivedCompany+"|1735787045|1748736000,"+liveCompany+"|1748736000|-" {
		t.Errorf("the rolled-back table holds %s, want both rows with their real ids and dates", got)
	}

	if _, err := dbmigrate.Down(ctx, conn, throughCore, 1); err != nil {
		t.Fatalf("rolling the core migration back: %v", err)
	}
	if got := scalar(t, conn, `SELECT count(*)::text FROM installation_state WHERE key = 'installation_company'`); got != "0" {
		t.Errorf("the rollback left %s company keys, want 0", got)
	}
}

// A database nobody has set up yet has no company, and the upgrade neither
// invents one nor fails.
func TestAnInstallationWithNoCompanyYetUpgradesWithoutOne(t *testing.T) {
	t.Parallel()
	ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
	if _, err := dbmigrate.Up(ctx, conn, throughCore, customNamespace(t)); err != nil {
		t.Fatalf("migrating up: %v", err)
	}
	if got := scalar(t, conn, `SELECT count(*)::text FROM installation_state WHERE key = 'installation_company'`); got != "0" {
		t.Errorf("an empty installation gained %s company keys, want 0", got)
	}
}

// An installation whose only company was archived is waiting for a setup claim.
// It upgrades with no company, so the claim still works afterwards.
func TestAnInstallationWithOnlyAnArchivedCompanyUpgradesWithoutOne(t *testing.T) {
	t.Parallel()
	ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
	if _, err := conn.Exec(ctx, `INSERT INTO workspace (id, archived_at) VALUES ('`+archivedCompany+`', now())`); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	if _, err := dbmigrate.Up(ctx, conn, throughCore, customNamespace(t)); err != nil {
		t.Fatalf("migrating up: %v", err)
	}
	if got := scalar(t, conn, `SELECT count(*)::text FROM installation_state WHERE key = 'installation_company'`); got != "0" {
		t.Errorf("an installation with no live company gained %s company keys, want 0", got)
	}
	if got := scalar(t, conn, `SELECT value->>'archived_companies' FROM installation_state WHERE key = 'archived_predecessor'`); got != "1" {
		t.Errorf("the archived count is %s, want 1", got)
	}
}

// Two live companies cannot run, so the upgrade stops and says why, instead of
// choosing whose audit rows and sealed secrets survive.
func TestTwoLiveCompaniesStopTheUpgradeWithAMessage(t *testing.T) {
	t.Parallel()
	ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
	if _, err := conn.Exec(ctx, `INSERT INTO workspace (id) VALUES ('`+archivedCompany+`'), ('`+liveCompany+`')`); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	_, err := dbmigrate.Up(ctx, conn, throughCore)
	if err == nil {
		t.Fatal("two live workspaces migrated, want the upgrade refused")
	}
	if !strings.Contains(err.Error(), "more than one live workspace") {
		t.Errorf("the refusal reads %q, want it to say more than one live workspace", err)
	}
	if got := scalar(t, conn, `SELECT count(*)::text FROM installation_state WHERE key = 'installation_company'`); got != "0" {
		t.Errorf("a refused upgrade left %s company keys, want 0", got)
	}
}

// With the table gone, the core migration has nothing to copy or remove.
// Rolling it back and applying it again leaves the company where it is.
func TestReplayingTheCoreMigrationAfterTheDropKeepsTheCompany(t *testing.T) {
	t.Parallel()
	ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
	if _, err := conn.Exec(ctx, `INSERT INTO workspace (id) VALUES ('`+liveCompany+`')`); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	if _, err := dbmigrate.Up(ctx, conn, throughCore, customNamespace(t)); err != nil {
		t.Fatalf("migrating up: %v", err)
	}
	if _, err := dbmigrate.Down(ctx, conn, throughCore, 1); err != nil {
		t.Fatalf("rolling the core migration back: %v", err)
	}
	company := `SELECT value->>'id' FROM installation_state WHERE key = 'installation_company'`
	if got := scalar(t, conn, company); got != liveCompany {
		t.Errorf("after the rollback the company key is %q, want %s", got, liveCompany)
	}
	if _, err := dbmigrate.Up(ctx, conn, throughCore); err != nil {
		t.Fatalf("applying the core migration again: %v", err)
	}
	if got := scalar(t, conn, company); got != liveCompany {
		t.Errorf("after the replay the company key is %q, want %s", got, liveCompany)
	}
}

// A live row the core migration left uncopied must not be dropped with the
// table: the drop refuses and the table stays.
func TestTheDropRefusesALiveRowNobodyCopied(t *testing.T) {
	t.Parallel()
	ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
	if _, err := conn.Exec(ctx, `INSERT INTO workspace (id) VALUES ('`+liveCompany+`')`); err != nil {
		t.Fatalf("seeding: %v", err)
	}
	if _, err := dbmigrate.Up(ctx, conn, throughCore); err != nil {
		t.Fatalf("migrating core up: %v", err)
	}
	if _, err := conn.Exec(ctx, `DELETE FROM installation_state WHERE key = 'installation_company'`); err != nil {
		t.Fatalf("removing the copy: %v", err)
	}
	_, err := dbmigrate.Up(ctx, conn, customNamespace(t))
	if err == nil || !strings.Contains(err.Error(), "does not name") {
		t.Fatalf("the drop with an uncopied live row = %v, want a refusal naming the missing copy", err)
	}
	if got := scalar(t, conn, `SELECT count(*)::text FROM workspace`); got != "1" {
		t.Errorf("the refused drop left %s rows, want the table with its 1 row", got)
	}
}

// A key naming another company, or an archived row nobody listed, is refused
// the same way.
func TestTheDropRefusesAKeyThatNamesAnotherCompanyOrAnUnlistedArchivedRow(t *testing.T) {
	t.Parallel()
	for name, damage := range map[string]string{
		"another company": `UPDATE installation_state SET value = '{"id": "` + archivedCompany + `"}' WHERE key = 'installation_company'`,
		"unlisted row":    `DELETE FROM installation_state WHERE key = 'archived_workspaces'`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, conn, throughCore := migrateToBeforeInstallationCompany(t)
			seedArchivedAndLiveCompany(ctx, t, conn)
			if _, err := dbmigrate.Up(ctx, conn, throughCore); err != nil {
				t.Fatalf("migrating core up: %v", err)
			}
			if _, err := conn.Exec(ctx, damage); err != nil {
				t.Fatalf("damaging the copy: %v", err)
			}
			if _, err := dbmigrate.Up(ctx, conn, customNamespace(t)); err == nil {
				t.Fatal("the drop went through over a copy that does not match the table")
			}
			if got := scalar(t, conn, `SELECT count(*)::text FROM workspace`); got != "2" {
				t.Errorf("the refused drop left %s rows, want 2", got)
			}
		})
	}
}
