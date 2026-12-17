// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/datatask"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// TwoTeams gives each representative a separate team so tests can compare row scopes.
type TwoTeams struct {
	Owner *pgx.Conn
	Pool  *pgxpool.Pool
	WS    ids.UUID
	Rep1  ids.UUID // team1
	Rep3  ids.UUID // team2
	Team1 ids.UUID
	Team2 ids.UUID
}

// SetupTwoTeams seeds two seats without system roles or feature stores.
func SetupTwoTeams(t *testing.T) *TwoTeams {
	t.Helper()
	db := testdb.New(t)
	ctx := context.Background()
	owner := FreshOwnerConn(t)
	e := &TwoTeams{
		Owner: owner, WS: ids.NewV7(),
		Rep1: ids.NewV7(), Rep3: ids.NewV7(), Team1: ids.NewV7(), Team2: ids.NewV7(),
	}
	SeedInstallation(ctx, t, owner, e.WS)
	for i, u := range []ids.UUID{e.Rep1, e.Rep3} {
		address := fmt.Sprintf("rep%d@search.test", i)
		if _, err := owner.Exec(ctx, `INSERT INTO app_user (id, email, display_name, email_domain_folded) VALUES ($1, $2, 'Rep', $3)`,
			u, address, owndomain.StoredOfAddress(address)); err != nil {
			t.Fatal(err)
		}
	}
	for _, tm := range []ids.UUID{e.Team1, e.Team2} {
		if _, err := owner.Exec(ctx, `INSERT INTO team (id, name) VALUES ($1, $2)`, tm, tm.String()); err != nil {
			t.Fatal(err)
		}
	}
	for u, tm := range map[ids.UUID]ids.UUID{e.Rep1: e.Team1, e.Rep3: e.Team2} {
		if _, err := owner.Exec(ctx, `INSERT INTO team_membership (team_id, user_id) VALUES ($1, $2)`, tm, u); err != nil {
			t.Fatal(err)
		}
	}

	pool, err := testdb.Pool(ctx, db.AppDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Register first so the check runs after the suite has released its connections.
	testdb.AssertPoolsQuiesced(t)
	e.Pool = pool
	return e
}

// SeedID seeds through the owner connection so the test can exercise a read-only seat.
func (e *TwoTeams) SeedID(t *testing.T, sql string, args ...any) ids.UUID {
	t.Helper()
	return SeedIDRow(t, e.Owner, sql, args...)
}

// Read and write grants cover the same objects so only the operation changes.
var teamObjects = []string{
	objContact, objCompany, objDeal, "lead", objActivity, objRelationship, objInstallationSettings, "product", "offer_template",
}

// TeamReadGrants returns a fresh map so one seat can narrow its access independently.
func TeamReadGrants() map[string]principal.ObjectGrant {
	grants := map[string]principal.ObjectGrant{}
	for _, object := range teamObjects {
		grants[object] = principal.ObjectGrant{Read: true}
	}
	return grants
}

// Admin can read every team's rows without gaining write access.
func (e *TwoTeams) Admin() context.Context {
	ctx := context.Background()
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + ids.NewV7().String(), UserID: ids.NewV7(),
		Permissions: principal.Permissions{Objects: TeamReadGrants(), RowScope: principal.RowScopeAll},
	})
}

// AsTeamRep uses the same grants as Admin within one team.
func (e *TwoTeams) AsTeamRep(user, team ids.UUID) context.Context {
	ctx := context.Background()
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user,
		TeamIDs:     []ids.UUID{team},
		Permissions: principal.Permissions{Objects: TeamReadGrants(), RowScope: principal.RowScopeTeam},
	})
}

// AsFullUser writes as Rep1 because the captured owner is a foreign key.
func (e *TwoTeams) AsFullUser() context.Context {
	grants := map[string]principal.ObjectGrant{}
	for _, object := range teamObjects {
		grants[object] = principal.ObjectGrant{Create: true, Read: true, Update: true}
	}
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + e.Rep1.String(), UserID: e.Rep1,
		Permissions: principal.Permissions{Objects: grants, RowScope: principal.RowScopeAll},
	})
}

// DB binds the pool to the seeded workspace.
func (e *TwoTeams) DB() *database.DB {
	return database.BindTo(e.Pool, ids.From[ids.WorkspaceKind](e.WS))
}

// GrantRole is Fixture.GrantRole for a workspace, which seeds no roles until
// a case asks for one.
func (e *TwoTeams) GrantRole(t *testing.T, user ids.UUID, roleKey string) {
	t.Helper()
	var seeded bool
	if err := e.Owner.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM role WHERE is_system)`).Scan(&seeded); err != nil {
		t.Fatalf("reading whether the shipped roles exist: %v", err)
	}
	if !seeded {
		SeedSystemRoleRows(context.Background(), t, e.Owner)
	}
	GrantSystemRole(e.Admin(), t, e.Pool, user, roleKey)
}

// RunDataTask is Fixture.RunDataTask for two teams.
func (e *TwoTeams) RunDataTask(ctx context.Context, t *testing.T, task datatask.Task) {
	t.Helper()
	e.RunDataTaskUntil(ctx, t, task, nil)
}

// RunDataTaskUntil is Fixture.RunDataTaskUntil for two teams.
func (e *TwoTeams) RunDataTaskUntil(ctx context.Context, t *testing.T, task datatask.Task, stop func() bool) {
	t.Helper()
	ws := Fixture{Pool: e.Pool}
	ws.RunDataTaskUntil(ctx, t, task, stop)
}
