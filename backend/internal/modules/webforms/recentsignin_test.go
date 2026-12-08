// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A signed form's secret is a credential, so a stale browser session proves
// its member again before one is sealed. A browser form stores none and asks
// for nothing.
func TestSealingAFormSecretNeedsARecentSignIn(t *testing.T) {
	store := NewStore(nil, nil).WithVault(keyvault.NewMemory())
	stale := auth.WithSessionProof(principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:stale"}), false)

	if _, _, err := store.storeSecret(stale, SenderServer, nil); !errors.As(err, new(auth.RecentSignInRequiredError)) {
		t.Errorf("minting a server form's secret on a stale session = %v, want a recent sign-in refusal", err)
	}
	if ref, _, err := store.storeSecret(stale, SenderBrowser, nil); err != nil || ref != nil {
		t.Errorf("a browser form on a stale session = %v, %v; want no secret and no refusal", ref, err)
	}
}
