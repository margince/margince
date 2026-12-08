// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// An AI tool client's secret is a credential: a stale browser session proves
// its member again before one is minted or replaced.
func TestAnAgentClientSecretNeedsARecentSignIn(t *testing.T) {
	admin := Identity{UserID: ids.UserID{UUID: ids.NewV7()}, Permissions: principal.Permissions{
		RoleKeys: []string{"admin"},
		Objects:  map[string]principal.ObjectGrant{agentClientObject: {Create: true, Read: true, Update: true, Delete: true}},
	}}
	stale := auth.WithSessionProof(t.Context(), false)
	svc := &Service{}

	_, _, registered := svc.RegisterAgentClient(stale, admin, RegisterAgentClientInput{Name: "Probe", RedirectURIs: []string{"https://tool.example/callback"}})
	_, rotated := svc.RotateAgentClientSecret(stale, admin, ids.NewV7())
	for act, err := range map[string]error{"registering a client": registered, "rotating its secret": rotated} {
		if !errors.As(err, new(auth.RecentSignInRequiredError)) {
			t.Errorf("%s on a stale session = %v, want a recent sign-in refusal", act, err)
		}
	}
}
