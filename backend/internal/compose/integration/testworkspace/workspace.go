// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package testworkspace seeds a real database for suites that bind their own stores.
package testworkspace

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Fixture holds the seeded workspace without binding any feature stores.
type Fixture struct {
	Pool *pgxpool.Pool
	WS   ids.UUID
	// Rep1 and Rep2 share a team. Rep3 belongs to the other team.
	Rep1, Rep2, Rep3 ids.UUID
	AdminUser        ids.UUID
	Team1, Team2     ids.UUID
	// Borrow Rep1's seat so a passport does not change seat counts.
	AgentPassport ids.UUID
}

// Setup leaves the admin off both teams so tests can distinguish unassigned seats.
func Setup(t *testing.T) *Fixture {
	t.Helper()
	db := testdb.New(t)
	ctx := context.Background()
	owner := FreshOwnerConn(t)
	e := &Fixture{
		WS: ids.NewV7(), Rep1: ids.NewV7(), Rep2: ids.NewV7(), Rep3: ids.NewV7(),
		AdminUser: ids.NewV7(),
		Team1:     ids.NewV7(), Team2: ids.NewV7(),
	}
	SeedInstallation(ctx, t, owner, e.WS)
	for i, user := range []ids.UUID{e.Rep1, e.Rep2, e.Rep3, e.AdminUser} {
		address := string(rune('a'+i)) + "@authz.test"
		if _, err := owner.Exec(ctx,
			`INSERT INTO app_user (id, email, display_name, email_domain_folded) VALUES ($1, $2, $3, $4)`,
			user, address, "Rep", owndomain.StoredOfAddress(address)); err != nil {
			t.Fatal(err)
		}
	}
	e.AgentPassport = ids.NewV7()
	if _, err := owner.Exec(ctx, `
		INSERT INTO passport (id, on_behalf_of, granted_by, token_hash, scopes, expires_at)
		VALUES ($1, $2, $2, encode(sha256($1::uuid::text::bytea), 'hex'), ARRAY['read', 'write'], now() + interval '30 days')`,
		e.AgentPassport, e.Rep1); err != nil {
		t.Fatal(err)
	}
	for _, team := range []ids.UUID{e.Team1, e.Team2} {
		if _, err := owner.Exec(ctx,
			`INSERT INTO team (id, name) VALUES ($1, $2)`, team, team.String()); err != nil {
			t.Fatal(err)
		}
	}
	for user, team := range map[ids.UUID]ids.UUID{e.Rep1: e.Team1, e.Rep2: e.Team1, e.Rep3: e.Team2} {
		if _, err := owner.Exec(ctx,
			`INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`,
			team, user); err != nil {
			t.Fatal(err)
		}
	}

	SeedSystemRoleRows(ctx, t, owner)

	pool, err := testdb.Pool(ctx, db.AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Test cleanups must release their connections before the pool check.
	testdb.AssertPoolsQuiesced(t)
	e.Pool = pool

	return e
}

// FreshOwnerConn gives tests a separate connection for concurrent queries and locks.
func FreshOwnerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), testdb.For(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if conn.IsClosed() {
			return
		}
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	return conn
}

// SeedInstallation supplies the company and settings that bootstrap would write together.
func SeedInstallation(ctx context.Context, t *testing.T, owner *pgx.Conn, ws ids.UUID) {
	t.Helper()
	if err := storekit.RecordInstallationTx(ctx, owner, ws, clocktest.Now(t)); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx,
		`INSERT INTO setting (key, value) VALUES
			('installation.name', '"Authz"'::jsonb),
			('installation.base_currency', '"EUR"'::jsonb),
			('installation.base_language', '"en"'::jsonb),
			('installation.timezone', '"UTC"'::jsonb)
		 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`); err != nil {
		t.Fatal(err)
	}
}

// SeedSystemRoleRows creates the shipped roles without granting any seat a role.
func SeedSystemRoleRows(ctx context.Context, t *testing.T, owner *pgx.Conn) {
	t.Helper()
	err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		_, err := identity.SeedSystemRoles(ctx, tx)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// DB pins the workspace so callers can bind a pool before any company exists.
func (e *Fixture) DB() *database.DB {
	return database.BindTo(e.Pool, ids.From[ids.WorkspaceKind](e.WS))
}

// As binds a full operation context for one human principal.
func (e *Fixture) As(user ids.UUID, teams []ids.UUID, perms principal.Permissions) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(),
		UserID: user, TeamIDs: teams, Permissions: perms,
	})
}

// Admin uses a real seat because manual creates can stamp the actor as owner.
func (e *Fixture) Admin() context.Context { return e.As(e.AdminUser, nil, AdminPerms) }
