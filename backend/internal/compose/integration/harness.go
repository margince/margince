// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"maps"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/extensionprivacy"
	"github.com/margince/margince/backend/internal/compose/installseam"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/modules/contracts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/modules/projects"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Env adds contract and cross-module merge behavior to the record fixture.
type Env struct {
	recordfixture.Env
	Contracts *contracts.Store
}

// Setup gives the test a migrated database of its own (testdb.New) and seeds
// the workspace/user/team fixture, returning the ready Env.
func Setup(t *testing.T) *Env {
	t.Helper()
	e := &Env{Env: *recordfixture.SetupWith(t, installseam.Deals())}
	// The registry a composition of no units hands its merge doors: the core
	// modules' declared tables.
	core, err := extensionprivacy.Registry(nil)
	if err != nil {
		t.Fatal(err)
	}
	e.bindStores(t, e.DB(), core)
	return e
}

// ProjectsStore shares the same company and deal readers with narrower suites.
func ProjectsStore(db *database.DB) *projects.Store { return recordfixture.ProjectsStore(db) }

// ContractsStore builds the contract store the way compose builds it.
//
// The rate resolver is why it exists. Activation freezes a contract's
// conversion, and a store built without one refuses every activation of a
// foreign-currency contract — deliberately, since a contract activated with no
// frozen rate is one the base-currency freeze guard cannot see. A suite calling
// contracts.NewStore directly would have to invent that seam, and would then be
// testing its own idea of the rate rather than the one production freezes.
func ContractsStore(db *database.DB, dealStore *deals.Store) *contracts.Store {
	return contracts.NewStore(db,
		func(ctx context.Context, tx pgx.Tx, currency string, asOf time.Time) (string, time.Time, error) {
			return dealStore.FreezeRateAt(ctx, tx, currency, asOf)
		},
		identity.TimezoneAppliedTx)
}

// SchemaPool opens the owner-privileged schema-change pool the
// customfields engine's DDL transaction rides — the
// integration stand-in for a mounted MARGINCE_SCHEMA_DSN, built from the
// same owner DSN the migration step uses.
func SchemaPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := database.NewPool(context.Background(), testdb.For(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// OnSeat binds the seat type a grant check must observe.
func OnSeat(ctx context.Context, seat principal.SeatType) context.Context {
	return testworkspace.OnSeat(ctx, seat)
}

// AgentWithCompanyRead represents the human granting access to the agent.
func AgentWithCompanyRead(e *Env) context.Context {
	return testworkspace.AgentWithCompanyRead(&e.Fixture)
}

// SchedulerPerms is RepPerms plus the activity grant the booking write
// needs; row scope stays team.
var SchedulerPerms = principal.Permissions{
	RoleKeys: []string{roleRep},
	Objects: map[string]principal.ObjectGrant{
		objContact:  {Create: true, Read: true, Update: true},
		objActivity: {Create: true, Read: true, Update: true},
	},
	RowScope: principal.RowScopeTeam,
}

// ApplyRiverSchema gives a suite River's schema on the harness-migrated
// database, as cmd/migrate does after core and custom. Every suite that drives a
// real River runner needs it present, and those sit here, in package compose,
// and in the sibling suite packages alike.
//
// Call it AFTER Setup — testdb.EnsureRiverSchema explains why the order matters
// and why the guard probes the table rather than a flag.
func ApplyRiverSchema(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	ownerPool, err := testdb.Pool(ctx, testdb.For(t).OwnerDSN)
	if err != nil {
		t.Fatalf("opening owner pool: %v", err)
	}
	if err := testdb.EnsureRiverSchema(ctx, ownerPool, jobs.Migrate); err != nil {
		t.Fatal(err)
	}
}

// withFullSignalGrant copies a permission set and adds the whole signal grant,
// which is what the real admin role holds (identity/internal/policy.go). It is
// a copy because principal.Permissions carries a map, and mutating the shared
// fixture would grant signals to every test in the package at once.
func withFullSignalGrant(base principal.Permissions) principal.Permissions {
	out := base
	out.Objects = make(map[string]principal.ObjectGrant, len(base.Objects)+1)
	maps.Copy(out.Objects, base.Objects)
	out.Objects["signal"] = principal.ObjectGrant{
		Create: true, Read: true, Update: true, Delete: true,
	}
	return out
}

// SeedMailFrom records a captured message before its sender has been resolved.
func SeedMailFrom(t *testing.T, address string, at time.Time) ids.UUID {
	t.Helper()
	owner := OwnerConn(t)
	id := SeedIDRow(t, owner, `INSERT INTO activity (id, kind, direction, subject, occurred_at, source, captured_by)
		VALUES ($1, 'email', 'inbound', 'hello', $2, 'gmail', 'connector:gmail')`, at)
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		if err := storekit.LockMeetingAttendeeWrites(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO activity_participant (activity_id, role, address, address_domain_folded)
   VALUES (@activity, 'from', @address, @domain)`, pgx.StrictNamedArgs{"activity": id, "address": address, "domain": owndomain.StoredOfAddress(address)})
		return err
	})
	if err != nil {
		t.Fatalf("seeding the sender: %v", err)
	}
	return id
}

// SameInstant distinguishes a missing timestamp from a present one.
func SameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}
