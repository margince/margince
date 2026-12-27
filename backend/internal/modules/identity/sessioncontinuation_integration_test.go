// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"context"
	"testing"
	"time"
)

func sessionShape(t *testing.T, e *revocationEnv, token string) (expires time.Time, provider bool) {
	t.Helper()
	err := e.svc.db.Pool().QueryRow(context.Background(),
		`SELECT expires_at, provider_authenticated FROM session WHERE token_hash = $1`, hashToken(token)).
		Scan(&expires, &provider)
	if err != nil {
		t.Fatalf("reading the session: %v", err)
	}
	return expires, provider
}

func TestAPasswordChangeContinuesTheSessionWithoutRenewingIt(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "changepw-continue")
	_, login, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, memberPassword, noDevice)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.db.Pool().Exec(context.Background(),
		`UPDATE session SET provider_authenticated = true,
		        expires_at = now() + interval '1 hour', idle_expires_at = now() + interval '30 minutes'
		  WHERE token_hash = $1`, hashToken(login.Token)); err != nil {
		t.Fatal(err)
	}
	before, _ := sessionShape(t, e, login.Token)

	fresh, err := e.svc.ChangePassword(sessionCtx(t, e, login.Token), memberPassword, newMemberPassword)
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if _, err := e.svc.Authenticate(e.wsOnlyCtx(), fresh); err != nil {
		t.Fatalf("the continued session does not authenticate: %v", err)
	}
	after, provider := sessionShape(t, e, fresh)
	if after.After(before) {
		t.Errorf("the continued session expires %v, after the one it replaces (%v)", after, before)
	}
	if !provider {
		t.Error("the continued session lost its provider sign-in")
	}
}
