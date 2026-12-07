// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

// Replacing a number's token and app secret runs the checks of a connect
// first. A refusal leaves the number on the credentials it had.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func (e *env) credentialRefs(t *testing.T, id ids.UUID) string {
	t.Helper()
	var refs string
	if err := e.owner.QueryRow(context.Background(),
		`SELECT credential_ref || '/' || events_credential_ref FROM channel_connection WHERE id = $1`, id).Scan(&refs); err != nil {
		t.Fatal(err)
	}
	return refs
}

func TestRefusedWhatsAppCredentialsLeaveTheNumberOnItsOwn(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, secret string
		token        whatsapptest.Token
		want         string
	}{
		{"an app secret of another app", "another-apps-secret", whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: "app-secret"}, capture.SetupAppSecretMismatch},
		{"an expired token", "app-secret", whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: true}, capture.SetupTokenRejected},
		{"a token of another business", "app-secret", whatsapptest.Token{App: "app1", Accounts: []string{"w2"}, Secret: "app-secret"}, capture.SetupAccountNotReadable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			graph := withGraph(t, e)
			live := e.connectUnder(t, "p1", "app-secret", "w1")
			before := e.credentialRefs(t, live.conn.ID)
			graph.Tokens["new"] = tc.token

			_, err := e.store.ReplaceWhatsAppCredentials(e.admin, live.conn.ID, "new", tc.secret, signupWebhook)
			if got := setupCode(err); got != tc.want {
				t.Fatalf("got %v (code %q), want %q", err, got, tc.want)
			}
			if e.credentialRefs(t, live.conn.ID) != before {
				t.Error("a refused replacement changed the number's credentials")
			}
		})
	}
}

func TestCheckedWhatsAppCredentialsReplaceTheNumbersAndKeepItsVerifyToken(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p1", "old-secret", "w1")
	graph.Tokens["new"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: "new-secret"}

	if _, err := e.store.ReplaceWhatsAppCredentials(e.rep, live.conn.ID, "new", "new-secret", signupWebhook); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's replacement got %v, want a permission denial", err)
	}
	if _, err := e.store.ReplaceWhatsAppCredentials(e.admin, live.conn.ID, " ", "new-secret", signupWebhook); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("a blank token got %v, want it refused before Meta", err)
	}
	conn, err := e.store.ReplaceWhatsAppCredentials(e.admin, live.conn.ID, "new", "new-secret", signupWebhook)
	if err != nil || conn.Status != "connected" {
		t.Fatalf("replacement = %+v, %v; want the number connected", conn, err)
	}
	if graph.Overrides["w1"].VerifyToken != live.verifyToken {
		t.Errorf("Meta was subscribed with verify token %q, want the number's own", graph.Overrides["w1"].VerifyToken)
	}
	body := []byte(strings.Replace(string(batch(change("p1", msg("wamid.new", "hi")))), `"id":"waba"`, `"id":"w1"`, 1))
	if rec := e.post(body, sign("new-secret", body)); rec.Code != http.StatusOK || e.rawRows(t) != 1 {
		t.Errorf("a delivery signed with the new app secret got %d and stored %d items, want it stored", rec.Code, e.rawRows(t))
	}
	if _, verify, err := e.store.WhatsAppVerification(e.admin, live.conn.ID); err != nil || verify != live.verifyToken {
		t.Errorf("verify token after the replacement = %q, %v; want it kept", verify, err)
	}
}
