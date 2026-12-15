// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package zaloedge_test

// What the admin's row reads about an OA's token pair. It says when the access
// token expires, when it was last renewed, and why the last renewal failed. Every
// writer of a pair keeps the times; a failed renewal keeps its class. Check
// setup renews through the renewal pass's own step.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/zalo/zalotest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// renewal is the row's renewal state, judged against the database clock.
type renewal struct {
	// expiresIn is whole minutes from now to token_expires_at, -1 when unset.
	expiresIn int
	renewed   bool
	refusal   string
}

func (e *env) renewal(t *testing.T, connection ids.UUID) renewal {
	t.Helper()
	var r renewal
	if err := e.owner.QueryRow(context.Background(), `SELECT coalesce(floor(extract(epoch FROM token_expires_at - now()) / 60)::int, -1),
		token_renewed_at IS NOT NULL, coalesce(token_renewal_refusal, '') FROM channel_connection WHERE id = $1`, connection).
		Scan(&r.expiresIn, &r.renewed, &r.refusal); err != nil {
		t.Fatal(err)
	}
	return r
}

func (e *env) listed(t *testing.T, connection ids.UUID) capture.ZaloOAConnection {
	t.Helper()
	conns, err := e.store.ListZaloOAConnections(e.admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range conns {
		if c.ID == connection {
			return c
		}
	}
	t.Fatalf("connection %s is not listed", connection)
	return capture.ZaloOAConnection{}
}

func (e *env) setRefusal(t *testing.T, connection ids.UUID, refusal string) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET token_renewal_refusal = $2 WHERE id = $1`, connection, refusal); err != nil {
		t.Fatal(err)
	}
}

func TestEveryWriterOfAPairKeepsWhenItsTokenExpiresAndClearsTheRefusal(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9993001", "k")
	// The fake issues tokens that live an hour (setup), the renewal pass's 25.
	if got := e.renewal(t, a.conn.ID); got.expiresIn < 55 || got.expiresIn > 60 || !got.renewed || got.refusal != "" {
		t.Fatalf("after the connect: %+v, want an expiry an hour ahead, a renewal time and no refusal", got)
	}
	listed := e.listed(t, a.conn.ID)
	if listed.TokenExpiresAt == nil || listed.TokenRenewedAt == nil || listed.TokenRenewalRefusal != nil {
		t.Errorf("the list read %v, %v, %v, want both times and no refusal", listed.TokenExpiresAt, listed.TokenRenewedAt, listed.TokenRenewalRefusal)
	}

	e.setRefusal(t, a.conn.ID, "unreachable")
	if err := e.renewer(newFakeZalo(t), e.vault).RenewWorkspace(context.Background(), e.ws); err != nil {
		t.Fatal(err)
	}
	if got := e.renewal(t, a.conn.ID); got.expiresIn < 24*60 || got.refusal != "" {
		t.Errorf("after a renewal pass: %+v, want the new pair's 25 hours and the refusal cleared", got)
	}

	e.setRefusal(t, a.conn.ID, "grant_refused")
	if err := e.replaceWithNewPair(a); err != nil {
		t.Fatal(err)
	}
	if got := e.renewal(t, a.conn.ID); got.expiresIn > 60 || got.refusal != "" {
		t.Errorf("after a replacement: %+v, want the replaced pair's hour and the refusal cleared", got)
	}
}

func TestAFailedRenewalKeepsWhyItFailed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answer     func(w http.ResponseWriter)
		failedSeal bool
		// unsealable names a sealed pair the vault no longer holds.
		unsealable bool
		// retried says the pass reports the failure, so the job runs again.
		retried bool
		status  string
		refusal string
	}{
		"Zalo refuses the refresh token": {
			answer: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte(`{"error":-118,"error_name":"Invalid refresh token"}`))
			},
			status:  "reauth_required",
			refusal: "grant_refused",
		},
		"the renewed pair cannot be sealed": {failedSeal: true, retried: true, status: "reauth_required", refusal: "renewal_lost"},
		"Zalo throttles the renewal": {
			answer: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":-32,"error_name":"rate limit"}`))
			},
			retried: true,
			status:  "connected",
			refusal: "rate_limited",
		},
		"the stored pair cannot be unsealed": {
			unsealable: true, retried: true, status: "connected", refusal: "renewal_failed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := setup(t)
			a := e.connect(t, "9993002", "k")
			f := newFakeZalo(t)
			if c.answer != nil {
				f.answer = func(w http.ResponseWriter, _ int32) { c.answer(w) }
			}
			vault := &failingPut{Vault: e.vault}
			vault.fail.Store(c.failedSeal)
			if c.unsealable {
				if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET credential_ref = 'gone' WHERE id = $1`, a.conn.ID); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.renewer(f, vault).RenewWorkspace(context.Background(), e.ws); (err != nil) != c.retried {
				t.Errorf("the pass answered %v, want an error only when it is to be retried (%v)", err, c.retried)
			}
			if got := e.renewal(t, a.conn.ID); e.status(t, a.conn.ID) != c.status || got.refusal != c.refusal || got.expiresIn > 60 {
				t.Errorf("status %s with %+v, want %s with refusal %s and the connect's expiry kept", e.status(t, a.conn.ID), got, c.status, c.refusal)
			}
			if listed := e.listed(t, a.conn.ID); listed.TokenRenewalRefusal == nil || *listed.TokenRenewalRefusal != c.refusal {
				t.Errorf("the list read refusal %v, want %s", listed.TokenRenewalRefusal, c.refusal)
			}
		})
	}
}

// aged moves the pair's last renewal back past the minutes in which Check
// setup keeps a fresh pair instead of renewing it.
func (e *env) aged(t *testing.T, connection ids.UUID) {
	t.Helper()
	if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET token_renewed_at = now() - interval '1 hour' WHERE id = $1`, connection); err != nil {
		t.Fatal(err)
	}
}

// checkRenewals counts the audit rows of renewals an admin's check made.
func (e *env) checkRenewals(t *testing.T, connection ids.UUID) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM audit_log WHERE entity_type = 'channel_connection' AND entity_id = $1 AND after->>'credentials_renewed' = 'true'`, connection)
}

func TestCheckSetupRenewsNowAndConfirmsTheOA(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.zalo.ExpiresIn = 90000
	a := e.connect(t, "9993003", "k")
	before := e.zalo.Refreshes()

	agent := principal.WithActor(e.admin, principal.Principal{
		Type: principal.PrincipalAgent, ID: "agent:" + ids.NewV7().String(),
		Permissions: principal.Permissions{RowScope: principal.RowScopeAll, Objects: map[string]principal.ObjectGrant{"channel_connection": {Read: true, Update: true}}},
	})
	for who, ctx := range map[string]context.Context{"a rep": e.rep, "an agent": agent} {
		if _, err := e.store.CheckZaloSetup(ctx, a.conn.ID); !errors.Is(err, apperrors.ErrPermissionDenied) {
			t.Fatalf("%s's check got %v, want a permission denial", who, err)
		}
	}
	fresh, err := e.store.CheckZaloSetup(e.admin, a.conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.Renewed || fresh.OA.ID != a.oaID || e.zalo.Refreshes() != before {
		t.Errorf("a check minutes after the connect answered %+v after %d renewals, want the OA read with the kept pair", fresh, e.zalo.Refreshes()-before)
	}

	e.aged(t, a.conn.ID)
	checked, err := e.store.CheckZaloSetup(e.admin, a.conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !checked.Renewed || checked.OA.ID != a.oaID || checked.OA.Name != "OA "+a.oaID || checked.ExpiresAt.IsZero() {
		t.Errorf("the check answered %+v, want a renewal, OA %s by Zalo's name and the new expiry", checked, a.oaID)
	}
	if e.zalo.Refreshes() != before+1 {
		t.Errorf("Zalo renewed %d pairs for the check, want 1 although the token was not due", e.zalo.Refreshes()-before)
	}
	if pair := e.sealedPair(t, a.conn.ID); pair["access_token"] != e.zalo.Issued(a.oaID) {
		t.Errorf("sealed access token %v, want the one the check's renewal issued", pair["access_token"])
	}
	if got := e.checkRenewals(t, a.conn.ID); got != 1 {
		t.Errorf("audit rows of a check's renewal = %d, want 1", got)
	}
	e.aged(t, a.conn.ID)
	if _, err := e.store.CheckZaloSetup(e.admin, ids.NewV7()); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("checking no connection got %v, want not found", err)
	}
}

// A check renews a pair the pass would not renew yet. When Zalo does not
// answer, that pair still works, so the row shows no failed renewal.
func TestACheckSetupZaloDoesNotAnswerLeavesAPairNotYetDueUnflagged(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.zalo.ExpiresIn = 90000
	a := e.connect(t, "9993008", "k")
	e.aged(t, a.conn.ID)

	e.zalo.RefreshDown = true
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloCheckNotRenewed {
		t.Fatalf("a check Zalo never answered got %v, want %s", err, capture.ZaloCheckNotRenewed)
	}
	if got := e.renewal(t, a.conn.ID); e.status(t, a.conn.ID) != "connected" || got.refusal != "" {
		t.Errorf("after an unanswered check of a pair not yet due: %s with %+v, want connected with no refusal", e.status(t, a.conn.ID), got)
	}
}

func TestACheckSetupZaloRefusesParksTheOAAsAPassDoes(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9993004", "k")
	e.aged(t, a.conn.ID)

	e.zalo.RefreshDown = true
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloCheckNotRenewed {
		t.Fatalf("a check Zalo never answered got %v, want %s", err, capture.ZaloCheckNotRenewed)
	}
	if got := e.renewal(t, a.conn.ID); e.status(t, a.conn.ID) != "connected" || got.refusal != "unreachable" {
		t.Errorf("after an unanswered check: %s with %+v, want connected with refusal unreachable", e.status(t, a.conn.ID), got)
	}

	e.zalo.RefreshDown = false
	e.zalo.Refresh = nil
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloCheckNeedsCredentials {
		t.Fatalf("a check Zalo refused got %v, want %s", err, capture.ZaloCheckNeedsCredentials)
	}
	if got := e.renewal(t, a.conn.ID); e.status(t, a.conn.ID) != "reauth_required" || got.refusal != "grant_refused" {
		t.Errorf("after a refused check: %s with %+v, want reauth_required with refusal grant_refused", e.status(t, a.conn.ID), got)
	}
	asked := e.zalo.Requests()
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloCheckNeedsCredentials || e.zalo.Requests() != asked {
		t.Errorf("a check of a parked OA got %v after %d calls to Zalo, want %s without asking Zalo", err, e.zalo.Requests()-asked, capture.ZaloCheckNeedsCredentials)
	}
	if got := e.checkRenewals(t, a.conn.ID); got != 0 {
		t.Errorf("audit rows of renewals = %d, want none when nothing was renewed", got)
	}

	e.zalo.Refresh = map[string]zalotest.Grant{}
	b := e.connect(t, "9993010", "k")
	e.aged(t, b.conn.ID)
	if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET credential_ref = 'gone' WHERE id = $1`, b.conn.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.CheckZaloSetup(e.admin, b.conn.ID); err == nil || zaloCode(err) != "" {
		t.Errorf("a check of a pair Margince cannot unseal got %v, want its own failure, not a Zalo refusal", err)
	}
	if got := e.renewal(t, b.conn.ID); e.status(t, b.conn.ID) != "connected" || got.refusal != "renewal_failed" {
		t.Errorf("after an unsealable check: %s with %+v, want connected with refusal renewal_failed", e.status(t, b.conn.ID), got)
	}
}

func TestACheckSetupKeepsAPairZaloRenewedAfterTheRequestEnded(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9993005", "k")
	e.aged(t, a.conn.ID)

	request, cancel := context.WithCancel(e.admin)
	// The admin closes the tab after Zalo answered, before the new pair is sealed.
	e.hook.beforePut = cancel
	if _, err := e.store.CheckZaloSetup(request, a.conn.ID); zaloCode(err) != capture.ZaloCheckOAUnread {
		t.Fatalf("a check whose request ended got %v, want %s once the pair is kept", err, capture.ZaloCheckOAUnread)
	}
	if pair := e.sealedPair(t, a.conn.ID); pair["access_token"] != e.zalo.Issued(a.oaID) || e.status(t, a.conn.ID) != "connected" {
		t.Errorf("sealed access token %v with status %s, want the renewed one, still connected", pair["access_token"], e.status(t, a.conn.ID))
	}
}

func TestACheckSetupDoesNotWaitForARenewalUnderWay(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9993006", "k")
	e.aged(t, a.conn.ID)

	pass, err := e.owner.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pass.Rollback(context.Background()); err != nil {
			t.Errorf("ending the held lock: %v", err)
		}
	})
	if _, err := pass.Exec(context.Background(), `SELECT 1 FROM channel_connection WHERE id = $1 FOR UPDATE`, a.conn.ID); err != nil {
		t.Fatal(err)
	}
	asked := e.zalo.Requests()
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloCheckRenewalRunning || e.zalo.Requests() != asked {
		t.Errorf("a check of a held pair got %v after %d calls to Zalo, want %s without asking Zalo", err, e.zalo.Requests()-asked, capture.ZaloCheckRenewalRunning)
	}
	if got := e.renewal(t, a.conn.ID); got.refusal != "" {
		t.Errorf("a check that met a running renewal recorded refusal %q, want none", got.refusal)
	}
}

func TestACheckSetupSaysWhatBecameOfAPairItCouldNotUse(t *testing.T) {
	t.Parallel()
	e := setup(t)

	other := e.connect(t, "9993007", "k")
	e.aged(t, other.conn.ID)
	// Zalo renews this account's refresh token into a pair of another OA.
	stored := e.sealedPair(t, other.conn.ID)
	e.grant("9993999", "app-secret-9993007", "unused", fmt.Sprint(stored["refresh_token"]))
	if _, err := e.store.CheckZaloSetup(e.admin, other.conn.ID); zaloCode(err) != capture.ZaloCheckOAMismatch {
		t.Errorf("a renewed pair of another OA got %v, want %s", err, capture.ZaloCheckOAMismatch)
	}

	lost := e.connect(t, "9993008", "k")
	e.aged(t, lost.conn.ID)
	e.hook.putErr = errors.New("vault is down")
	_, err := e.store.CheckZaloSetup(e.admin, lost.conn.ID)
	e.hook.putErr = nil
	if zaloCode(err) != capture.ZaloCheckNeedsCredentials {
		t.Errorf("a renewed pair that could not be sealed got %v, want %s", err, capture.ZaloCheckNeedsCredentials)
	}
	if got := e.renewal(t, lost.conn.ID); e.status(t, lost.conn.ID) != "reauth_required" || got.refusal != "renewal_lost" {
		t.Errorf("after the lost pair: %s with %+v, want reauth_required with refusal renewal_lost", e.status(t, lost.conn.ID), got)
	}
}
