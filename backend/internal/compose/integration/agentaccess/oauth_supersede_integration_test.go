// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package agentaccess

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration"
)

// registerSecondClient performs a second DCR registration on the same
// harness, the way a second install of one product would: it goes through
// POST /oauth/register directly rather than a fresh setupOAuth, so the new
// client shares the workspace and human that o's own client_id was
// registered under.
func registerSecondClient(t *testing.T, o *oauthEnv) string {
	t.Helper()
	var registered struct {
		ClientID string `json:"client_id"`
	}
	if status := o.Call(t, "POST", "/oauth/register", integration.AnyMap{
		"client_name": "night agent (second install)", "redirect_uris": []string{oauthRedirect},
	}, nil, &registered); status != http.StatusCreated || registered.ClientID == "" {
		t.Fatalf("second DCR → %d %+v", status, registered)
	}
	return registered.ClientID
}

// grantIDForLiveGrant reads the id of the one LIVE grant a client_id
// currently owns. Called immediately after a connect for that client_id and
// before any later consent can touch it, so "the live one" is unambiguous
// even once the test goes on to mint further grants for other clients.
func grantIDForLiveGrant(t *testing.T, o *oauthEnv, clientID string) string {
	t.Helper()
	var grantID string
	if err := o.Owner.QueryRow(context.Background(),
		`SELECT id FROM oauth_grant WHERE client_id = $1 AND revoked_at IS NULL`,
		clientID).Scan(&grantID); err != nil {
		t.Fatalf("reading the live grant for client %q: %v", clientID, err)
	}
	return grantID
}

// grantLiveByID reports whether one grant, named by id rather than by
// client_id, is still live — the by-id counterpart of grantRevoked, needed
// once a test holds more than one grant row and grantRevoked's single-row
// assumption no longer fits.
func grantLiveByID(t *testing.T, o *oauthEnv, grantID string) bool {
	t.Helper()
	var revokedAt *time.Time
	if err := o.Owner.QueryRow(context.Background(),
		`SELECT revoked_at FROM oauth_grant WHERE id = $1`, grantID).Scan(&revokedAt); err != nil {
		t.Fatalf("reading grant %q: %v", grantID, err)
	}
	return revokedAt == nil
}

func TestReconsentKeepsIndependentRefreshChains(t *testing.T) {
	t.Parallel()
	o := setupOAuth(t)
	first, refresh := o.connect(t)
	second, other := o.connect(t)
	if !o.accessTokenWorks(t, first) || !o.accessTokenWorks(t, second) {
		t.Fatal("both consents must remain live")
	}
	_, successor := o.renewedAccess(t, refresh)
	renewed, _ := o.renewedAccess(t, successor)
	o.refuseRenewal(t, refresh, nil)
	if o.accessTokenWorks(t, renewed) || !o.accessTokenWorks(t, second) {
		t.Fatal("reuse must end only the affected connection")
	}
	survivor, _ := o.renewedAccess(t, other)
	if !o.accessTokenWorks(t, survivor) {
		t.Fatal("the other connection lost its refresh chain")
	}
}

func TestTwoRegistrationsOfOneProductSurviveEachOther(t *testing.T) {
	t.Parallel()
	o := setupOAuth(t)

	laptopAccess, _ := o.connect(t)
	laptopGrantID := grantIDForLiveGrant(t, o, o.clientID)

	desktopClientID := registerSecondClient(t, o)
	o.clientID = desktopClientID
	desktopAccess, _ := o.connect(t)
	desktopGrantID := grantIDForLiveGrant(t, o, o.clientID)

	if !grantLiveByID(t, o, laptopGrantID) || !grantLiveByID(t, o, desktopGrantID) {
		t.Fatal("two client registrations are two connections; neither supersedes the other")
	}
	if !o.accessTokenWorks(t, laptopAccess) || !o.accessTokenWorks(t, desktopAccess) {
		t.Fatal("neither connection's access token should have been touched by the other's consent")
	}
}

func TestReplacementCommitsOnlyWithTheSelectedClientsExchange(t *testing.T) {
	t.Parallel()
	o := setupOAuth(t)
	first, refresh := o.connect(t)
	grant := grantIDForLiveGrant(t, o, o.clientID)
	second, _ := o.connect(t)
	consent := func() string {
		form := o.armConsent(t, url.Values{"scope": {"read write offline_access"}})
		form.Set("scopes", "read write")
		form.Set("replace_grant", grant)
		status, location, _ := o.postConsent(t, form)
		if status != http.StatusFound {
			t.Fatalf("consent returned %d", status)
		}
		redirect, err := url.Parse(location)
		if err != nil {
			t.Fatal(err)
		}
		return redirect.Query().Get("code")
	}
	original := o.clientID
	o.clientID = registerSecondClient(t, o)
	if consent() != "" {
		t.Fatal("another client could replace this connection")
	}
	o.clientID = original
	code := consent()
	stale := consent()
	if code == "" || stale == "" || !o.accessTokenWorks(t, first) {
		t.Fatal("consent alone must leave the connection live")
	}
	if status, _ := o.exchange(t, url.Values{"code": {code}}); status != http.StatusOK {
		t.Fatalf("exchange returned %d", status)
	}
	if o.accessTokenWorks(t, first) || !o.accessTokenWorks(t, second) {
		t.Fatal("replacement must revoke only the selected grant")
	}
	o.refuseRenewal(t, refresh, nil)
	if status, _ := o.exchange(t, url.Values{"code": {stale}}); status != http.StatusBadRequest {
		t.Fatal("stale replacement accepted")
	}
}
