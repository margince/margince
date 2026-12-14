// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

// What Connect with Meta again may renew, who may run it, and what its audit
// row keeps, over a real Postgres with Meta faked.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// secondGrant is a second Connect with Meta by business A, whose token Meta
// ends 60 days after the first.
func (e *env) secondGrant(t *testing.T, graph *whatsapptest.Graph) capture.WhatsAppGrant {
	t.Helper()
	graph.Tokens["biz-a2"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret, ExpiresAt: firstTokenEnd(t).AddDate(0, 0, 60)}
	graph.Codes["code-a2"] = "biz-a2"
	return e.signupGrant(t, "code-a2")
}

func (e *env) renew(ctx context.Context, id ids.UUID, grant capture.WhatsAppGrant) error {
	_, _, _, err := e.store.ConnectWhatsAppSignup(ctx, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", RenewsConnection: id}, signupWebhook)
	return err
}

// A number entered by hand under the business's own app keeps getting that
// app's deliveries, signed with its secret. The shared secret must not replace it.
func TestConnectWithMetaAgainLeavesANumberOnItsOwnAppAlone(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	own, _, err := e.store.ConnectWhatsApp(e.admin, capture.ConnectWhatsAppRequest{
		WABAID: "w1", PhoneNumberID: "p1", DisplayPhone: "+49 30 1234567",
		AccessToken: "own-app-token", AppSecret: "own-app-secret", ReaderTeam: e.team,
	})
	if err != nil {
		t.Fatal(err)
	}
	before := e.connectionState(t, own.ID)

	err = e.renew(e.admin, own.ID, e.secondGrant(t, graph))
	if got := setupCode(err); got != capture.SetupNumberOnOwnApp {
		t.Fatalf("renewing a number on its own app got %v (code %q), want %q", err, got, capture.SetupNumberOnOwnApp)
	}
	if after := e.connectionState(t, own.ID); after != before {
		t.Errorf("the refused renewal changed the connection: %s before, %s after", before, after)
	}
	if _, subscribed := graph.Overrides["w1"]; subscribed {
		t.Error("the refused renewal subscribed the shared app to the account")
	}
}

// Renewal changes the connection, so a role that may only create one is
// refused before Meta is asked.
func TestAnAdminWhoMayOnlyCreateConnectionsCannotRenewOne(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	before := e.connectionState(t, first.ID)
	grant := e.secondGrant(t, graph)
	admin, ok := principal.Actor(e.admin)
	if !ok {
		t.Fatal("the admin context has no actor")
	}
	createOnly := human(context.Background(), e.ws, admin.UserID, principal.ObjectGrant{Read: true, Create: true})

	if err := e.renew(createOnly, first.ID, grant); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Fatalf("a create-only role renewing got %v, want a permission denial", err)
	}
	if after := e.connectionState(t, first.ID); after != before {
		t.Errorf("the refused renewal changed the connection: %s before, %s after", before, after)
	}
}

// The stored account must still be the account the signup names.
func TestARenewalForAnotherAccountIsRefused(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET channel_id = 'w-moved' WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	before := e.connectionState(t, first.ID)

	if got := setupCode(e.renew(e.admin, first.ID, e.secondGrant(t, graph))); got != capture.SetupNumberNotInAccount {
		t.Fatalf("renewing a number stored under another account got code %q, want %q", got, capture.SetupNumberNotInAccount)
	}
	if after := e.connectionState(t, first.ID); after != before {
		t.Errorf("the refused renewal changed the connection: %s before, %s after", before, after)
	}
}

// expiryAudit reads the token end the connection's latest rotation recorded,
// before and after.
func (e *env) expiryAudit(t *testing.T, id ids.UUID) (before, after *time.Time) {
	t.Helper()
	var images [2][]byte
	if err := e.owner.QueryRow(context.Background(), `SELECT before, after FROM audit_log
		 WHERE entity_id = $1 AND after ? 'credentials_replaced' ORDER BY id DESC LIMIT 1`, id).Scan(&images[0], &images[1]); err != nil {
		t.Fatal(err)
	}
	var ends [2]struct {
		End *time.Time `json:"token_expires_at"`
	}
	for i, image := range images {
		if err := json.Unmarshal(image, &ends[i]); err != nil {
			t.Fatal(err)
		}
	}
	return ends[0].End, ends[1].End
}

func TestARenewalAndAReplacementAuditTheTokensEnd(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	if err := e.renew(e.admin, first.ID, e.secondGrant(t, graph)); err != nil {
		t.Fatal(err)
	}
	secondEnd := firstTokenEnd(t).AddDate(0, 0, 60)
	if before, after := e.expiryAudit(t, first.ID); before == nil || !before.Equal(firstTokenEnd(t)) || after == nil || !after.Equal(secondEnd) {
		t.Errorf("the renewal audited the end %v -> %v, want %v -> %v", before, after, firstTokenEnd(t), secondEnd)
	}

	graph.Tokens["pasted"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret}
	if _, err := e.store.ReplaceWhatsAppCredentials(e.admin, first.ID, "pasted", signupApp.Secret, signupWebhook); err != nil {
		t.Fatal(err)
	}
	if before, after := e.expiryAudit(t, first.ID); before == nil || !before.Equal(secondEnd) || after != nil {
		t.Errorf("Replace credentials audited the end %v -> %v, want %v -> none", before, after, secondEnd)
	}
}

// The app's own subscriptions are read with its ID and secret, so Meta's
// refusal there names the secret, not the number's working token.
func TestACoexistenceCheckWhoseAppSecretMetaRefusesNamesTheSecret(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	graph.AppFields[signupApp.ID] = []string{"messages", "smb_message_echoes"}
	conn, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, e.signupGrant(t, "code-a"),
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	graph.Numbers["w1"][0].IsOnBizApp = true
	graph.Apps[signupApp.ID] = "a-rotated-secret"

	_, _, err = e.store.CheckWhatsAppSetup(e.admin, conn.ID, signupWebhook)
	if got := setupCode(err); got != capture.SetupAppSecretMismatch {
		t.Errorf("checking with an app secret Meta refuses got %v (code %q), want %q", err, got, capture.SetupAppSecretMismatch)
	}
}

// The picker listed the number before another admin changed it. A renewal of a
// gone connection and a new-number pick of a connected one are both refused.
func TestASignupPickedBeforeAnotherAdminChangedTheNumberIsRefused(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	before := e.connectionState(t, first.ID)
	_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, e.secondGrant(t, graph),
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook)
	if got := setupCode(err); got != capture.SetupSelectionChanged {
		t.Fatalf("a new-number pick of a number connected meanwhile got %v (code %q), want %q", err, got, capture.SetupSelectionChanged)
	}
	if after := e.connectionState(t, first.ID); after != before {
		t.Errorf("the refused pick changed the connection: %s before, %s after", before, after)
	}

	if err := e.store.DisconnectWhatsApp(e.admin, first.ID); err != nil {
		t.Fatal(err)
	}
	graph.Codes["code-a3"] = "biz-a2"
	if got := setupCode(e.renew(e.admin, first.ID, e.signupGrant(t, "code-a3"))); got != capture.SetupSelectionChanged {
		t.Fatalf("a renewal of a number disconnected meanwhile got code %q, want %q", got, capture.SetupSelectionChanged)
	}
	if live := e.liveWhatsApp(t); live != 0 {
		t.Errorf("the refused renewal left %d live numbers, want 0", live)
	}
}
