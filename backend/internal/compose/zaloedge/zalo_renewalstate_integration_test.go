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
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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
			refusal: "unreachable",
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

func TestCheckSetupRenewsNowAndConfirmsTheOA(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.zalo.ExpiresIn = 90000
	a := e.connect(t, "9993003", "k")
	before := e.zalo.Refreshes()

	if _, err := e.store.CheckZaloSetup(e.rep, a.conn.ID); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a rep's check got %v, want a permission denial", err)
	}
	checked, err := e.store.CheckZaloSetup(e.admin, a.conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if checked.OA.ID != a.oaID || checked.OA.Name != "OA "+a.oaID || checked.ExpiresAt.IsZero() {
		t.Errorf("the check answered %+v, want OA %s by Zalo's name and the new expiry", checked, a.oaID)
	}
	if e.zalo.Refreshes() != before+1 {
		t.Errorf("Zalo renewed %d pairs for the check, want 1 although the token was not due", e.zalo.Refreshes()-before)
	}
	if pair := e.sealedPair(t, a.conn.ID); pair["access_token"] != e.zalo.Issued(a.oaID) {
		t.Errorf("sealed access token %v, want the one the check's renewal issued", pair["access_token"])
	}
	if _, err := e.store.CheckZaloSetup(e.admin, ids.NewV7()); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("checking no connection got %v, want not found", err)
	}
}

func TestACheckSetupZaloRefusesParksTheOAAsAPassDoes(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a := e.connect(t, "9993004", "k")

	e.zalo.RefreshDown = true
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloUnreachable {
		t.Fatalf("a check Zalo never answered got %v, want %s", err, capture.ZaloUnreachable)
	}
	if got := e.renewal(t, a.conn.ID); e.status(t, a.conn.ID) != "connected" || got.refusal != "unreachable" {
		t.Errorf("after an unanswered check: %s with %+v, want connected with refusal unreachable", e.status(t, a.conn.ID), got)
	}

	e.zalo.RefreshDown = false
	e.zalo.Refresh = nil
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloGrantRefused {
		t.Fatalf("a check Zalo refused got %v, want %s", err, capture.ZaloGrantRefused)
	}
	if got := e.renewal(t, a.conn.ID); e.status(t, a.conn.ID) != "reauth_required" || got.refusal != "grant_refused" {
		t.Errorf("after a refused check: %s with %+v, want reauth_required with refusal grant_refused", e.status(t, a.conn.ID), got)
	}
	asked := e.zalo.Requests()
	if _, err := e.store.CheckZaloSetup(e.admin, a.conn.ID); zaloCode(err) != capture.ZaloGrantRefused || e.zalo.Requests() != asked {
		t.Errorf("a check of a parked OA got %v after %d calls to Zalo, want %s without asking Zalo", err, e.zalo.Requests()-asked, capture.ZaloGrantRefused)
	}
}
