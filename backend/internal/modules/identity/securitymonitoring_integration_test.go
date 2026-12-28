// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"errors"
	"testing"
)

func TestMonitoringOffKeepsTheAccountLockAndDropsLoginDetails(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "monitoring")
	ctx := e.wsOnlyCtx()
	settings := e.allowanceSettings()
	if _, err := settings.UpdateInstallation(e.asMember(), InstallationPatch{SecurityMonitoring: new(false)}); err == nil {
		t.Fatal("member changed monitoring")
	}
	set := func(on bool) {
		t.Helper()
		got, err := settings.UpdateInstallation(e.wsCtx(e.admin), InstallationPatch{SecurityMonitoring: &on})
		if err != nil || got.SecurityMonitoring != on {
			t.Fatalf("monitoring=%v, err=%v", got.SecurityMonitoring, err)
		}
	}
	set(false)
	defer set(true)
	count := func() int {
		var n int
		if err := e.owner.QueryRow(ctx, "SELECT count(*) FROM system_log WHERE action IN ('login','mfa_challenge_failed')").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count()
	e.signIn(t, "Test Browser")
	for range lockoutThreshold {
		if _, _, err := e.svc.Login(ctx, e.member.Email, "wrong password", noDevice); !errors.Is(err, ErrBadCredentials) {
			t.Fatal(err)
		}
	}
	if _, _, err := e.svc.Login(ctx, e.member.Email, memberPassword, noDevice); !errors.Is(err, ErrBadCredentials) {
		t.Fatal("account did not lock")
	}
	var clean bool
	if err := e.owner.QueryRow(ctx, `SELECT ip IS NULL AND user_agent IS NULL FROM session WHERE user_id=$1 ORDER BY created_at DESC LIMIT 1`, e.member.UserID).Scan(&clean); err != nil || !clean {
		t.Fatalf("session clean=%v,err=%v", clean, err)
	}
	if after := count(); after != before {
		t.Fatalf("recorded %d login events", after-before)
	}
}
