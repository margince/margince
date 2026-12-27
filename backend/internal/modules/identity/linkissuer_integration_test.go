// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"context"
	"errors"
	"testing"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestASetPasswordLinkDiesWithItsIssuersAuthorityOverTheTarget(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "link-issuer")
	issuerRole := e.customRole(t, "Member admin", "rep", map[string]storedGrant{objectUserAdmin: fullGrant})
	const next = "a fresh link password!"

	link := func(t *testing.T, handle string) (issuer, target Identity, raw string) {
		t.Helper()
		issuer = e.seat(t, "issuer-"+handle, issuerRole)
		target = e.seat(t, "target-"+handle, "rep")
		// An issuer is a member who has signed in, not one still invited.
		if _, err := e.owner.Exec(context.Background(),
			`UPDATE app_user SET status = 'active' WHERE id = $1`, issuer.UserID); err != nil {
			t.Fatal(err)
		}
		raw, _, err := e.svc.IssuePasswordLink(e.wsCtx(issuer), issuer, target.UserID)
		if err != nil {
			t.Fatalf("issuing the link: %v", err)
		}
		return issuer, target, raw
	}
	// Redeeming is audited, so it needs the correlation id the HTTP layer mints.
	redeem := func(raw string) error {
		return e.svc.RedeemPasswordReset(principal.WithCorrelationID(e.wsOnlyCtx(), ids.NewV7()), raw, next)
	}

	_, _, raw := link(t, "unchanged")
	if err := redeem(raw); err != nil {
		t.Fatalf("a link whose issuer still outranks the target: %v", err)
	}

	_, target, raw := link(t, "promoted")
	if err := e.svc.ChangeUserRole(e.wsCtx(e.admin), e.admin, target.UserID, roleAdmin); err != nil {
		t.Fatalf("promoting the target: %v", err)
	}
	if err := redeem(raw); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("redeeming after the target outranks the issuer: %v, want ErrNotFound", err)
	}

	issuer, _, raw := link(t, "demoted")
	if err := e.svc.ChangeUserRole(e.wsCtx(e.admin), e.admin, issuer.UserID, "rep"); err != nil {
		t.Fatalf("demoting the issuer: %v", err)
	}
	if err := redeem(raw); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("redeeming after the issuer lost member administration: %v, want ErrNotFound", err)
	}
}
