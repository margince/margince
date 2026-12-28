// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"errors"
	"testing"
)

func TestAPassportIsNotMintedOnAnEndedSession(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "mint-ended-session")
	_, login, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, memberPassword, noDevice)
	if err != nil {
		t.Fatal(err)
	}
	// Admitted while the session stood, which is what an in-flight request holds.
	held, err := e.svc.Authenticate(e.wsOnlyCtx(), login.Token)
	if err != nil {
		t.Fatal(err)
	}
	ctx := withHumanPrincipal(e.wsOnlyCtx(), held)
	in := IssuePassportInput{Scopes: []string{"read"}}
	if _, err := e.svc.IssuePassport(ctx, held, in); err != nil {
		t.Fatalf("a standing session could not mint: %v", err)
	}

	if _, err := e.svc.ChangePassword(sessionCtx(t, e, login.Token), memberPassword, newMemberPassword); err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.IssuePassport(ctx, held, in); !errors.Is(err, errMintingSessionEnded) {
		t.Fatalf("minting on a revoked session: %v, want errMintingSessionEnded", err)
	}
}
