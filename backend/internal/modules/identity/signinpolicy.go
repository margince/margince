// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

// The sign-in policy: which providers an installation offers and whether it
// enforces SSO or MFA. Split from installationsettings.go, which owns the
// broadly-readable aggregate — this projection answers to authentication_policy
// instead, so who may sign in and how never rides on the read every role makes.

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// signInPolicyReadActor names the entry read this projection performs after it
// has already admitted the caller. A SYSTEM actor for the same reason the login
// screen's read uses one: the question is what this INSTALLATION offers, not
// what this reader may see, and the reader's own authority was settled one line
// above.
const signInPolicyReadActor = "system:sign_in_policy_read"

// SignInPolicyView is the sign-in policy as its own read sees it: which providers
// the installation offers, and the two enforcement switches.
type SignInPolicyView struct {
	Providers  []string
	RequireSSO bool
	RequireMFA bool
	// GroupRoleMap is the stored group→role grant map (OidcGroupRoleMap),
	// read here rather than on the aggregate for the same reason the
	// providers are: which directory group grants admin is authentication
	// administration, not something every installation_settings reader needs.
	GroupRoleMap map[string]string
}

// SignInPolicy answers which providers the installation offers and whether it
// enforces SSO or MFA, gated on `authentication_policy` rather than on the
// settings aggregate around it.
//
// THE GATE HERE IS THE WHOLE SECURITY OF THIS READ. The provider/SSO/MFA
// entries are defined on installation_settings — moving them would make every
// read of the aggregate demand this grant and take the name, timezone and
// currency with it, which every role is meant to read — so this checks the
// caller first and then reads as the installation. A system principal bypasses
// object RBAC entirely, so removing or weakening the Require below does not
// merely widen this endpoint, it removes its only gate.
//
// OidcGroupRoleMap is the exception: it is defined on authentication_policy so
// that WRITING it is admin-only (it grants roles), and it is safe there for a
// read precisely because it is never read through the installation aggregate —
// only here, behind this gate and then as the installation, and on the
// anonymous login path.
func (s *InstallationSettingsStore) SignInPolicy(ctx context.Context) (SignInPolicyView, error) {
	if err := auth.Require(ctx, authenticationPolicyObject, principal.ActionRead); err != nil {
		return SignInPolicyView{}, err
	}
	// Only after the caller is admitted, and read as the installation.
	readCtx := s.asInstallation(ctx)
	chosen, err := config.StoredVal(readCtx, s.config, EnabledOidcProviders)
	if err != nil {
		return SignInPolicyView{}, fmt.Errorf("identity: reading the sign-in policy: %w", err)
	}
	requireSSO, err := config.StoredVal(readCtx, s.config, RequireSSO)
	if err != nil {
		return SignInPolicyView{}, fmt.Errorf("identity: reading the sign-in policy: %w", err)
	}
	requireMFA, err := config.StoredVal(readCtx, s.config, RequireMFA)
	if err != nil {
		return SignInPolicyView{}, fmt.Errorf("identity: reading the sign-in policy: %w", err)
	}
	groupRoleMap, err := config.StoredVal(readCtx, s.config, OidcGroupRoleMap)
	if err != nil {
		return SignInPolicyView{}, fmt.Errorf("identity: reading the sign-in policy: %w", err)
	}
	return SignInPolicyView{Providers: chosen, RequireSSO: requireSSO, RequireMFA: requireMFA, GroupRoleMap: groupRoleMap}, nil
}

// SSOEnforced reports whether the installation has closed the password path — for
// a login-path gate rather than a user-facing read, so it carries no
// auth.Require: it runs where there is no principal to gate on and decides
// whether a request may proceed. Read as the installation, the same system actor
// SignInPolicy uses once its own gate has passed.
func (s *InstallationSettingsStore) SSOEnforced(ctx context.Context) (bool, error) {
	enforced, err := config.StoredVal(s.asInstallation(ctx), s.config, RequireSSO)
	if err != nil {
		return false, fmt.Errorf("identity: reading the enforced-SSO policy: %w", err)
	}
	return enforced, nil
}

// AdmissionSettings are the stored settings every authenticated request applies.
type AdmissionSettings struct {
	IndividualPerformance bool
	RequireMFA            bool
	// BaseLanguage is the installation's base language, which a request whose
	// reader chose no language is answered in. Empty when it was not read.
	BaseLanguage string
}

// AdmissionSettings reads all three in one statement, inside the admission
// transaction, so a request needs no transaction of its own for them. Its
// config carries the same boot locks IndividualPerformanceTx reads through
// config.Bound().
func (s *InstallationSettingsStore) AdmissionSettings(ctx context.Context, tx pgx.Tx) (AdmissionSettings, error) {
	allowed, required, base, err := config.StoredApplyTripleTx(ctx, tx, s.config, IndividualPerformance, RequireMFA, BaseLanguage)
	if err != nil {
		return AdmissionSettings{}, fmt.Errorf("identity: reading the admission settings: %w", err)
	}
	return AdmissionSettings{IndividualPerformance: allowed, RequireMFA: required, BaseLanguage: base}, nil
}

// GroupRoleMap reports the stored group→role grant map for the sign-in path.
// Like SSOEnforced it gates on no caller, and a failed read propagates: "no
// grants" would sign a member in without a role an admin mapped.
//
// It reads INSIDE the caller's transaction — the one the grant itself commits
// in — so the map an admin retires between a pre-transaction read and the
// commit cannot still hand out the role it no longer holds.
func (s *InstallationSettingsStore) GroupRoleMap(ctx context.Context, tx pgx.Tx) (map[string]string, error) {
	m, err := config.StoredValTx(s.asInstallation(ctx), tx, s.config, OidcGroupRoleMap)
	if err != nil {
		return nil, fmt.Errorf("identity: reading the group-role grant map: %w", err)
	}
	return m, nil
}

// asInstallation stamps the read as the installation's own system principal —
// the workspace and correlation id ride from the caller, so the read stays
// attributable to the trace that asked.
func (s *InstallationSettingsStore) asInstallation(ctx context.Context) context.Context {
	return principal.WithActor(ctx, principal.Principal{
		Type: principal.PrincipalSystem,
		ID:   signInPolicyReadActor,
	})
}
