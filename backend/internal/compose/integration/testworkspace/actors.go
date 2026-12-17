// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import (
	"context"
	"maps"
	"testing"

	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// OnSeat puts ctx's actor on the seat named. As binds no seat, which reads as a
// read seat: it may write through a store and is offered no write.
func OnSeat(ctx context.Context, seat principal.SeatType) context.Context {
	p, ok := principal.Actor(ctx)
	if !ok {
		panic("OnSeat: the context carries no actor")
	}
	p.SeatType = seat
	return principal.WithActor(ctx, p)
}

// AutomationCtx acts as the system on behalf of the specified owner.
func (e *Fixture) AutomationCtx(owner ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem, ID: "system", OnBehalfOf: owner,
	})
}

// AgentCtx acts on behalf of Rep1 with the seeded passport.
func (e *Fixture) AgentCtx() context.Context {
	return e.AgentCtxWithPassport(e.AgentPassport)
}

// AgentFor gives each acting agent a distinct passport.
func (e *Fixture) AgentFor(t *testing.T, human ids.UUID, teams []ids.UUID, perms principal.Permissions) context.Context {
	t.Helper()
	return e.AgentOnPassport(t, human, teams, perms, ids.New[ids.PassportKind]())
}

// AgentOnPassport binds a known passport when the test needs to follow its writes.
func (e *Fixture) AgentOnPassport(t *testing.T, human ids.UUID, teams []ids.UUID, perms principal.Permissions, passport ids.PassportID) context.Context {
	t.Helper()
	teamIDs := make([]ids.TeamID, 0, len(teams))
	for _, team := range teams {
		teamIDs = append(teamIDs, ids.From[ids.TeamKind](team))
	}
	agent := identity.AgentIdentity{
		PassportID:  passport,
		WorkspaceID: ids.From[ids.WorkspaceKind](e.WS),
		OnBehalfOf:  ids.From[ids.UserKind](human),
		SeatType:    string(principal.SeatFull),
		Scopes:      principal.ScopeSet{principal.ScopeRead: {}, principal.ScopeWrite: {}},
		Teams:       teamIDs,
		Permissions: perms,
	}
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, agent.Principal())
}

// AgentCtxWithPassport varies the passport while keeping Rep1 as the human.
func (e *Fixture) AgentCtxWithPassport(passportID ids.UUID) context.Context {
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:test", SeatType: principal.SeatFull,
		PassportID: passportID, OnBehalfOf: e.Rep1,
	})
}

// AgentWithCompanyRead grants the agent company reads across teams.
func AgentWithCompanyRead(e *Fixture) context.Context {
	// A shared grant map would silently widen other tests’ permissions.
	perms := AccountRepPerms
	perms.Objects = make(map[string]principal.ObjectGrant, len(AccountRepPerms.Objects))
	maps.Copy(perms.Objects, AccountRepPerms.Objects)
	perms.RowScope = principal.RowScopeAll
	ctx := context.Background()
	ctx = principal.WithCorrelationID(ctx, ids.NewV7())
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:test", SeatType: principal.SeatFull,
		UserID: e.Rep1, OnBehalfOf: e.Rep1, Permissions: perms,
	})
}

// ShareForWriting gives the listed subjects write access to one record.
func (e *Fixture) ShareForWriting(t *testing.T, recordType string, record ids.UUID, subjectType string, subjects ...ids.UUID) {
	t.Helper()
	for _, subject := range subjects {
		if subjectType == "user" {
			e.GrantRole(t, subject, "rep")
		}
		if _, err := identity.NewService(e.Pool).CreateRecordGrant(e.Admin(), identity.CreateGrantInput{
			RecordType: recordType, RecordID: record, SubjectType: subjectType, SubjectID: subject, Access: "write",
		}); err != nil {
			t.Fatalf("sharing the %s for writing: %v", recordType, err)
		}
	}
}

// ActivityLifecyclePerms is a bounded rep who holds every object grant
// the three mutators ask for. The flaw is inverted — an unbounded admin
// short-circuits the scope clause — so the fixture must be team-scoped.
var ActivityLifecyclePerms = principal.Permissions{
	RoleKeys: []string{"rep"},
	Objects: map[string]principal.ObjectGrant{
		"contact":  {Create: true, Read: true, Update: true},
		"activity": {Create: true, Read: true, Update: true, Delete: true},
	},
	RowScope: principal.RowScopeTeam,
}
