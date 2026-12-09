// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package auth

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

var everyAction = principal.ObjectGrant{Create: true, Read: true, Update: true, Delete: true}

func TestAStaleSessionMayReadButNotChangeRoles(t *testing.T) {
	stale := WithSessionProof(grantedCtx("role_admin", everyAction), false)

	if err := Require(stale, "role_admin", principal.ActionRead); err != nil {
		t.Errorf("reading roles on a stale session = %v, want allowed", err)
	}
	err := Require(stale, "role_admin", principal.ActionUpdate)
	if !errors.As(err, new(RecentSignInRequiredError)) || !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("changing a role on a stale session = %v, want a recent sign-in refusal", err)
	}
	if err := RequireAny(stale, "role_admin", principal.ActionCreate, principal.ActionDelete); !errors.As(err, new(RecentSignInRequiredError)) {
		t.Errorf("RequireAny on a stale session = %v, want a recent sign-in refusal", err)
	}
	if err := Require(WithSessionProof(grantedCtx("role_admin", everyAction), true), "role_admin", principal.ActionUpdate); err != nil {
		t.Errorf("changing a role on a fresh session = %v, want allowed", err)
	}
}

func TestOnlyARefusalForTheGrantItselfOutranksTheProof(t *testing.T) {
	stale := WithSessionProof(grantedCtx("contact", principal.ObjectGrant{Read: true}), false)
	err := Require(stale, "role_admin", principal.ActionUpdate)
	if errors.As(err, new(RecentSignInRequiredError)) || !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a stale session with no role grant = %v, want the plain refusal", err)
	}
	if err := Require(WithSessionProof(grantedCtx("contact", everyAction), false), "contact", principal.ActionUpdate); err != nil {
		t.Errorf("editing a contact on a stale session = %v, want allowed", err)
	}
}

func TestACallWithNoSessionHasNothingToProve(t *testing.T) {
	agent := principal.WithActor(t.Context(), principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:test",
		Permissions: principal.Permissions{Objects: map[string]principal.ObjectGrant{"user_admin": everyAction}},
	})
	if err := Require(WithSessionProof(agent, false), "user_admin", principal.ActionDelete); err != nil {
		t.Errorf("an agent = %v, want allowed", err)
	}
	if err := Require(grantedCtx("user_admin", everyAction), "user_admin", principal.ActionDelete); err != nil {
		t.Errorf("a human with no session proof bound = %v, want allowed", err)
	}
}

func TestAMemberWhoMayChangeRolesHoldsAnAdminAct(t *testing.T) {
	if !AllowsAnAdminAct(principal.Permissions{Objects: map[string]principal.ObjectGrant{"user_admin": {Update: true}}}) {
		t.Error("a member who may change members holds no admin act")
	}
	if AllowsAnAdminAct(principal.Permissions{Objects: map[string]principal.ObjectGrant{"user_admin": {Read: true}, "deal": everyAction}}) {
		t.Error("a member who may only read members holds an admin act")
	}
}

func TestACheckThatAlsoAdmitsAReadAsksForNoProof(t *testing.T) {
	stale := WithSessionProof(grantedCtx("user_admin", everyAction), false)
	if err := RequireAny(stale, "user_admin", principal.ActionRead, principal.ActionUpdate); err != nil {
		t.Errorf("reading a member on a stale session = %v, want allowed", err)
	}
}
