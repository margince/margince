// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

type adminAct struct {
	method, path string
	body         any
	succeeds     int
}

// The admin acts a session must have proved its member recently for: minting a
// passport, changing roles and members, and sealing a connection's credentials.
func adminActs(member string) []adminAct {
	secret := "GOCSPX-recent-sign-in"
	return []adminAct{
		{"POST", "/v1/passports", AnyMap{"label": "minted after a proof", "scopes": []string{"read"}}, http.StatusCreated},
		{"POST", "/v1/roles", AnyMap{"copy_from": "rep", "name": "Proved role"}, http.StatusCreated},
		{"PUT", "/v1/installation/oauth-apps/google", crmcontracts.ConnectorAppInput{
			ClientId: "222-recent.apps.googleusercontent.com", ClientSecret: &secret,
		}, http.StatusNoContent},
		{"POST", "/v1/users/" + member + "/deactivate", nil, http.StatusOK},
	}
}

func TestAnAdminActNeedsARecentSignIn(t *testing.T) {
	t.Parallel()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	vault, err := keyvault.New(keyvault.Config{RootKey: key, Pool: apptest.EarlyPool(t)})
	if err != nil {
		t.Fatal(err)
	}
	e := apptest.SetupAppWithOptions(t, compose.WithKeyvault(vault))
	e.BootstrapWorkspace(t)
	e.DescribeCompany(t)
	member := createdID(t, e, "/v1/users", AnyMap{
		"email": "leaving@example.com", "display_name": "Lee Leaving", "role": "rep",
	})
	if _, err = e.Owner.Exec(context.Background(),
		`UPDATE session SET proved_at = now() - interval '16 minutes' WHERE revoked_at IS NULL`); err != nil {
		t.Fatal(err)
	}

	for _, act := range adminActs(member) {
		var refusal struct {
			Code string `json:"code"`
		}
		if status := e.Call(t, act.method, act.path, act.body, nil, &refusal); status != http.StatusForbidden || refusal.Code != "recent_sign_in_required" {
			t.Errorf("%s %s on a proof 16 minutes old → %d %q, want 403 recent_sign_in_required", act.method, act.path, status, refusal.Code)
		}
	}
	// Work that is not an admin act goes on with no new proof.
	mustCall(t, e, "POST", "/v1/companies", AnyMap{"source": "manual", "display_name": "Unproved Ltd"}, http.StatusCreated, nil)

	var wrong struct {
		Code string `json:"code"`
	}
	if status := e.Call(t, "POST", "/v1/auth/reauthenticate", AnyMap{"password": "not-the-password"}, nil, &wrong); status != http.StatusUnauthorized || wrong.Code != "current_password_invalid" {
		t.Fatalf("a wrong password → %d %q, want 401 current_password_invalid", status, wrong.Code)
	}
	mustCall(t, e, "POST", "/v1/auth/reauthenticate", AnyMap{"password": apptest.AdminPassword}, http.StatusNoContent, nil)

	for _, act := range adminActs(member) {
		if status := e.Call(t, act.method, act.path, act.body, nil, nil); status != act.succeeds {
			t.Errorf("%s %s after a new proof → %d, want %d", act.method, act.path, status, act.succeeds)
		}
	}
}
