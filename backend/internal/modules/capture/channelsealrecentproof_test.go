// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// Every channel secret is sealed in one place, which asks a stale browser
// session for a new proof whatever route reached it.
func TestSealingAChannelSecretNeedsARecentSignIn(t *testing.T) {
	stale := auth.WithSessionProof(principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:stale"}), false)
	if _, err := (&ChannelStore{}).sealSecret(stale, ids.NewV7(), "bot token", "123:token"); !errors.As(err, new(auth.RecentSignInRequiredError)) {
		t.Errorf("sealing a bot token on a stale session = %v, want a recent sign-in refusal", err)
	}
}
