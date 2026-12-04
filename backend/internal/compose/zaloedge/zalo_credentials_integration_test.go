// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package zaloedge_test

// The check of a Zalo grant before it is saved, over a real Postgres and a fake
// Zalo. A refusal saves nothing, and a refusal Margince can decide on its own
// comes before Zalo spends the pasted refresh token.

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func zaloCode(err error) string {
	if refused, ok := errors.AsType[*capture.ZaloSetupError](err); ok {
		return refused.Code
	}
	return ""
}

func (e *env) connectRequest(oaID string, team ids.UUID) capture.ConnectZaloOARequest {
	return capture.ConnectZaloOARequest{
		OAID: oaID, AppID: appID, DisplayName: "Shop", AppSecret: "app-secret", OASecretKey: "oa-key",
		AccessToken: "access", RefreshToken: "refresh", ReaderTeam: team,
	}
}

func (e *env) secrets() int { return e.vault.(interface{ Count() int }).Count() }

func (e *env) zaloRows(t *testing.T) int {
	return e.count(t, `SELECT count(*) FROM channel_connection WHERE provider = 'zalo_oa'`)
}

func TestAConnectWithTokensOfAnotherOAWritesNothingAndSpendsNothing(t *testing.T) {
	e := setup(t)
	e.grant("9992002", "app-secret", "access", "refresh")

	_, err := e.store.ConnectZaloOA(e.admin, e.connectRequest("9992001", e.team))
	if zaloCode(err) != capture.ZaloOAMismatch {
		t.Fatalf("got %v, want %s", err, capture.ZaloOAMismatch)
	}
	if e.zaloRows(t) != 0 || e.secrets() != 0 || e.zalo.Refreshes() != 0 {
		t.Errorf("a refused connect left %d rows and %d secrets after %d refreshes, want none", e.zaloRows(t), e.secrets(), e.zalo.Refreshes())
	}
}

func TestAConnectTheSeatWouldRefuseIsRefusedBeforeZalo(t *testing.T) {
	e := setup(t)
	e.grant("9992003", "app-secret", "access", "refresh")

	_, err := e.store.ConnectZaloOA(e.admin, e.connectRequest("9992003", ids.NewV7()))
	if _, team := errors.AsType[*capture.ReaderTeamError](err); !team {
		t.Fatalf("got %v, want a reader team refusal", err)
	}
	if e.zalo.Requests() != 0 || e.zaloRows(t) != 0 {
		t.Errorf("a refused reader team reached Zalo %d times and left %d rows, want neither", e.zalo.Requests(), e.zaloRows(t))
	}
}

func TestASecondConnectOfAConnectedOAIsRefusedBeforeZalo(t *testing.T) {
	e := setup(t)
	e.connect(t, "9992006", "k")
	reached := e.zalo.Requests()

	_, err := e.store.ConnectZaloOA(e.admin, e.connectRequest("9992006", e.team))
	if !errors.Is(err, apperrors.ErrConflict) {
		t.Fatalf("got %v, want a conflict: the OA is connected", err)
	}
	if e.zalo.Requests() != reached || e.zaloRows(t) != 1 {
		t.Errorf("a refused second connect reached Zalo %d more times and left %d rows, want none and 1", e.zalo.Requests()-reached, e.zaloRows(t))
	}
}

func TestAConnectSealsThePairZaloRenewed(t *testing.T) {
	e := setup(t)
	a := e.connect(t, "9992004", "k")

	if pair := e.sealedPair(t, a.conn.ID); pair["access_token"] != "zalo-access-1" || pair["refresh_token"] != "zalo-refresh-1" {
		t.Errorf("sealed pair = %v, want the renewed pair: Zalo spent the pasted refresh token", pair)
	}
}

func TestReplacedZaloCredentialsAreCheckedAgainstTheConnectedOA(t *testing.T) {
	e := setup(t)
	a := e.connect(t, "9992005", "old-key")
	before := e.credentialRef(t, a.conn.ID)
	replacement := capture.ZaloReplacement{AccessToken: "access-new", RefreshToken: "refresh-new", AppSecret: "app-secret-new", OASecretKey: "new-key"}

	e.grant("9992099", "app-secret-new", "access-new", "refresh-new")
	if _, err := e.store.ReplaceZaloCredentials(e.admin, a.conn.ID, replacement); zaloCode(err) != capture.ZaloOAMismatch {
		t.Fatalf("tokens of another OA got %v, want %s", err, capture.ZaloOAMismatch)
	}
	if e.credentialRef(t, a.conn.ID) != before {
		t.Fatal("a refused replacement changed the connection's credentials")
	}
	if _, err := e.store.ReplaceZaloCredentials(e.rep, a.conn.ID, replacement); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's replacement got %v, want a permission denial", err)
	}

	e.grant(a.oaID, "app-secret-new", "access-new", "refresh-new")
	conn, err := e.store.ReplaceZaloCredentials(e.admin, a.conn.ID, replacement)
	if err != nil || conn.Status != "connected" || conn.OAID != a.oaID {
		t.Fatalf("replacement = %+v, %v; want the same OA, connected", conn, err)
	}
	if pair := e.sealedPair(t, a.conn.ID); pair["access_token"] != "zalo-access-2" || pair["refresh_token"] != "zalo-refresh-2" {
		t.Errorf("sealed pair = %v, want the second pair Zalo renewed in place of the spent one", pair)
	}
	body := inbound(a.oaID, "5550001", "msg-new-key", "hi")
	if rec := e.post(body, sign("new-key", body)); rec.Code != http.StatusOK || e.rawRows(t) != 1 {
		t.Errorf("an event signed with the new OA secret key got %d and stored %d items, want it stored", rec.Code, e.rawRows(t))
	}
	if _, err := e.store.ReplaceZaloCredentials(e.admin, ids.NewV7(), replacement); !errors.Is(err, apperrors.ErrNotFound) {
		t.Errorf("replacing the credentials of no connection got %v, want not found", err)
	}
}

// A replacement whose save meets another admin's replacement leaves that one
// standing: the renewer's rotation alone is sealed over.
func TestAZaloReplacementDoesNotOverwriteAnotherAdminsReplacement(t *testing.T) {
	e := setup(t)
	a := e.connect(t, "9992007", "old-key")
	var theirs [2]string
	e.hook.beforePut = func() {
		ws := ids.From[ids.WorkspaceKind](e.ws)
		token, err := e.hook.Vault.Put(context.Background(), ws, []byte(`{"access_token":"theirs","refresh_token":"theirs"}`))
		if err != nil {
			t.Fatal(err)
		}
		events, err := e.hook.Vault.Put(context.Background(), ws, []byte(`{"app_secret":"theirs","oa_secret_key":"their-key"}`))
		if err != nil {
			t.Fatal(err)
		}
		theirs = [2]string{string(token), string(events)}
		if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET credential_ref = $2, events_credential_ref = $3 WHERE id = $1`,
			a.conn.ID, theirs[0], theirs[1]); err != nil {
			t.Fatal(err)
		}
	}
	e.grant(a.oaID, "app-secret-new", "access-new", "refresh-new")

	_, err := e.store.ReplaceZaloCredentials(e.admin, a.conn.ID, capture.ZaloReplacement{
		AccessToken: "access-new", RefreshToken: "refresh-new", AppSecret: "app-secret-new", OASecretKey: "new-key",
	})
	if zaloCode(err) != capture.ZaloTokenSpent {
		t.Fatalf("a replacement that lost to another got %v, want %s", err, capture.ZaloTokenSpent)
	}
	var token, events string
	if err := e.owner.QueryRow(context.Background(), `SELECT credential_ref, events_credential_ref FROM channel_connection WHERE id = $1`,
		a.conn.ID).Scan(&token, &events); err != nil {
		t.Fatal(err)
	}
	if token != theirs[0] || events != theirs[1] {
		t.Errorf("the connection holds %s/%s, want the other admin's replacement %s/%s", token, events, theirs[0], theirs[1])
	}
}
