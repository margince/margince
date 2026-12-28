// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
)

// A consent grants an agent standing authority, so it asks for the recent proof
// a hand-minted passport asks for. The Service has no database: a consent that
// passed the gate on a stale session could only panic.
func TestAConsentNeedsARecentSignIn(t *testing.T) {
	svc := &Service{}
	member := withHumanPrincipal(t.Context(), Identity{})
	consent := func(recent bool, scopes string) error {
		_, err := svc.mintConsentedAuthorizationCode(auth.WithSessionProof(member, recent),
			Identity{}, "", consentChoice{scopes: scopes}, authorizeRequest{})
		return err
	}

	if err := consent(false, "read"); !errors.As(err, new(auth.RecentSignInRequiredError)) {
		t.Errorf("consent on a stale session = %v, want a recent sign-in refusal", err)
	}
	// A recent proof passes the gate and reaches the next check.
	if err := consent(true, "admin"); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("consent on a recent session = %v, want ErrInvalidArgument for its scope", err)
	}
}
