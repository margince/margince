// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package settings

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// staleSession is a member whose browser session proved them too long ago.
func staleSession(t *testing.T) context.Context {
	t.Helper()
	member := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:stale"})
	return auth.WithSessionProof(member, false)
}

func TestASignInRuleOrASealedSecretAsksAStaleSessionToSignInAgain(t *testing.T) {
	asking := map[string]Definition{
		"sign-in rule":  Define[bool]("identity.probe_rule", "installation_settings", "update", false, nil).AsSignInRule(),
		"sealed secret": Define[string]("identity.probe_ref", "installation_settings", "update", "", nil).AsSecretReference(),
	}
	for name, def := range asking {
		if err := RequireRecentSignInFor(staleSession(t), def); !errors.As(err, new(auth.RecentSignInRequiredError)) {
			t.Errorf("a %s on a stale session = %v, want a recent sign-in refusal", name, err)
		}
	}
	plain := Define[string]("identity.probe_name", "installation_settings", "update", "", nil)
	if err := RequireRecentSignInFor(staleSession(t), plain); err != nil {
		t.Errorf("a plain setting on a stale session = %v, want allowed", err)
	}
}

func TestAnAgentChangesASignInRuleWithNoSessionToProve(t *testing.T) {
	agent := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalAgent, ID: "agent:probe"})
	rule := Define[bool]("identity.probe_rule", "installation_settings", "update", false, nil).AsSignInRule()
	if err := RequireRecentSignInFor(auth.WithSessionProof(agent, false), rule); err != nil {
		t.Errorf("an agent = %v, want allowed", err)
	}
}
