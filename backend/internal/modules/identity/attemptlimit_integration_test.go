// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

// Every proof of an account is judged under its member row lock, so parallel
// attempts and second-factor proofs share the one lockout.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/clocktest"
)

func TestASignInWaitsForTheFailureThatLocksTheAccount(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "login-waits")

	signedIn := make(chan error, 1)
	err := e.svc.db.Tx(e.wsOnlyCtx(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(context.Background(),
			`UPDATE app_user SET failed_login_count = $2, locked_until = now() + interval '15 minutes' WHERE id = $1`,
			e.member.UserID, lockoutThreshold); err != nil {
			return err
		}
		go func() {
			_, _, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, memberPassword, noDevice)
			signedIn <- err
		}()
		waitForABlockedBackend(t, tx, "locktype = 'transactionid'")
		return nil
	})
	if err != nil {
		t.Fatalf("the locking write: %v", err)
	}
	if err := <-signedIn; !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("right password behind the locking write = %v, want ErrBadCredentials", err)
	}
}

func TestConcurrentWrongPasswordsCannotOutrunTheLockout(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "login-burst")

	const burst = 3 * lockoutThreshold
	results := make(chan error, burst)
	var wg sync.WaitGroup
	for range burst {
		wg.Go(func() {
			_, _, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, "not-the-password", noDevice)
			results <- err
		})
	}
	wg.Wait()
	close(results)

	for err := range results {
		if !errors.Is(err, ErrBadCredentials) {
			t.Fatalf("burst attempt: err=%v, want ErrBadCredentials", err)
		}
	}
	// A guess that found the account locked was not judged, so it counted nothing.
	if count, lockedUntil := lockoutColumns(t, e); count != lockoutThreshold || lockedUntil == nil {
		t.Errorf("after a burst: count=%d locked_until=%v, want %d and a lock", count, lockedUntil, lockoutThreshold)
	}
	e.atInstant(clocktest.Now(t).Add(lockoutDuration + time.Minute))
	if _, session, err := e.svc.Login(e.wsOnlyCtx(), e.member.Email, memberPassword, noDevice); err != nil || session.Token == "" {
		t.Fatalf("right password after the lock lapsed: %v", err)
	}
}

func TestWrongReauthenticationCodesLockTheAccount(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "reauth-code-lockout")
	e.withVault()
	base := time.Unix(1_760_000_000, 0)
	e.atInstant(base)
	session := e.signIn(t, "member's laptop")
	secret := e.enrolMemberMFA(t)
	e.atInstant(base.Add(totpStep))
	ctx := e.asMember()
	// Enrolment ended every other session, this one included.
	if _, err := e.owner.Exec(context.Background(),
		`UPDATE session SET revoked_at = NULL WHERE token_hash = $1`, hashToken(session)); err != nil {
		t.Fatal(err)
	}

	for attempt := 1; attempt <= lockoutThreshold; attempt++ {
		if err := e.svc.Reauthenticate(ctx, session, "", "000000"); !errors.Is(err, errBadMFACode) {
			t.Fatalf("wrong code %d: err=%v, want errBadMFACode", attempt, err)
		}
	}
	if n := mfaFailureRows(t, e); n != lockoutThreshold {
		t.Errorf("mfa_challenge_failed rows = %d, want %d", n, lockoutThreshold)
	}
	code, _ := totpCodeAt(secret, e.svc.now(), totpDigits)
	if err := e.svc.Reauthenticate(ctx, session, "", code); !errors.Is(err, errAccountLocked) {
		t.Fatalf("right code while locked: err=%v, want errAccountLocked", err)
	}

	e.atInstant(base.Add(lockoutDuration + 2*totpStep))
	code, _ = totpCodeAt(secret, e.svc.now(), totpDigits)
	if err := e.svc.Reauthenticate(ctx, session, "", code); err != nil {
		t.Fatalf("right code after the lock lapsed: %v", err)
	}
}
