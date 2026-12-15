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
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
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

// signupNumber reads how the signup's number list shows p1.
func (e *env) signupNumber(t *testing.T, app whatsapp.SignupApp, grant capture.WhatsAppGrant) capture.WhatsAppSignupNumber {
	t.Helper()
	numbers, err := e.store.WhatsAppSignupNumbers(e.admin, app, grant)
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(numbers, func(n capture.WhatsAppSignupNumber) bool { return n.Number.ID == "p1" })
	if at < 0 {
		t.Fatalf("the signup's numbers %+v hold no p1", numbers)
	}
	return numbers[at]
}

// A number entered by hand keeps its pasted token, which may never end; the
// signup's token would start to warn and then end it.
func TestConnectWithMetaAgainLeavesANumberEnteredByHandAlone(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	byHand, _, err := e.store.ConnectWhatsApp(e.admin, capture.ConnectWhatsAppRequest{
		WABAID: "w1", PhoneNumberID: "p1", DisplayPhone: "+49 30 1234567",
		AccessToken: "permanent-token", AppSecret: signupApp.Secret, ReaderTeam: e.team,
	})
	if err != nil {
		t.Fatal(err)
	}
	if kind := e.listedSignupKind(t, byHand.ID); kind != "" {
		t.Errorf("a number entered by hand lists signupKind %q, want none", kind)
	}
	before := e.connectionState(t, byHand.ID)
	grant := e.secondGrant(t, graph)
	if listed := e.signupNumber(t, signupApp, grant); listed.Connection == nil || *listed.Connection != byHand.ID || listed.Renewal != capture.RenewalEnteredByHand {
		t.Errorf("the picker lists the number as %+v, want its connection marked entered by hand", listed)
	}

	err = e.renew(e.admin, byHand.ID, grant)
	if got := setupCode(err); got != capture.SetupNumberEnteredByHand {
		t.Fatalf("renewing a number entered by hand got %v (code %q), want %q", err, got, capture.SetupNumberEnteredByHand)
	}
	if after := e.connectionState(t, byHand.ID); after != before {
		t.Errorf("the refused renewal changed the connection: %s before, %s after", before, after)
	}
	if _, subscribed := graph.Overrides["w1"]; subscribed {
		t.Error("the refused renewal subscribed the shared app to the account")
	}
}

// A number another Meta app's signup connected still gets that app's
// deliveries, signed with its secret. The installation's app must not take it.
func TestConnectWithMetaAgainLeavesANumberOfAnotherMetaAppAlone(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	before := e.connectionState(t, first.ID)
	replaced := whatsapp.SignupApp{ID: "another-meta-app", Secret: signupApp.Secret, ConfigID: "cfg"}
	graph.Apps[replaced.ID] = replaced.Secret
	graph.Tokens["biz-other"] = whatsapptest.Token{App: replaced.ID, Accounts: []string{"w1"}, Secret: replaced.Secret, ExpiresAt: firstTokenEnd(t)}
	graph.Codes["code-other"] = "biz-other"
	grant, err := e.store.ExchangeWhatsAppSignup(e.admin, replaced, "code-other", "https://crm.example/callback", false)
	if err != nil {
		t.Fatal(err)
	}
	if listed := e.signupNumber(t, replaced, grant); listed.Renewal != capture.RenewalOwnApp {
		t.Errorf("the picker lists the number as %+v, want it marked as on its own app", listed)
	}

	_, _, _, err = e.store.ConnectWhatsAppSignup(e.admin, replaced, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", RenewsConnection: first.ID}, signupWebhook)
	if got := setupCode(err); got != capture.SetupNumberOnOwnApp {
		t.Fatalf("renewing a number of another Meta app got %v (code %q), want %q", err, got, capture.SetupNumberOnOwnApp)
	}
	if after := e.connectionState(t, first.ID); after != before {
		t.Errorf("the refused renewal changed the connection: %s before, %s after", before, after)
	}
}

// resetAppSecret is the admin resetting the Meta app's secret in Meta and
// saving the new one, with business A logging in through it again.
func (e *env) resetAppSecret(t *testing.T, graph *whatsapptest.Graph) (whatsapp.SignupApp, capture.WhatsAppGrant) {
	t.Helper()
	reset := whatsapp.SignupApp{ID: signupApp.ID, Secret: "reset-secret", ConfigID: signupApp.ConfigID}
	graph.Apps[reset.ID] = reset.Secret
	graph.Tokens["biz-a2"] = whatsapptest.Token{App: reset.ID, Accounts: []string{"w1"}, Secret: reset.Secret, ExpiresAt: firstTokenEnd(t).AddDate(0, 0, 60)}
	graph.Codes["code-a2"] = "biz-a2"
	grant, err := e.store.ExchangeWhatsAppSignup(e.admin, reset, "code-a2", "https://crm.example/callback", false)
	if err != nil {
		t.Fatal(err)
	}
	return reset, grant
}

// renewsWithResetSecret renews the connection through the reset app, and
// checks that deliveries now need the new secret.
func (e *env) renewsWithResetSecret(t *testing.T, graph *whatsapptest.Graph, id ids.UUID) {
	t.Helper()
	reset, grant := e.resetAppSecret(t, graph)
	if listed := e.signupNumber(t, reset, grant); listed.Renewal != capture.RenewalRenews {
		t.Errorf("after the secret reset the picker lists the number as %+v, want it renewed", listed)
	}
	renewed, _, setup, err := e.store.ConnectWhatsAppSignup(e.admin, reset, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", RenewsConnection: id}, signupWebhook)
	if err != nil {
		t.Fatalf("Connect with Meta again after the secret reset got %v (code %q), want the number renewed", err, setupCode(err))
	}
	if renewed.ID != id || !setup.Renewed || e.liveWhatsApp(t) != 1 {
		t.Errorf("renewed connection %s (renewed %v, %d live), want %s renewed in place", renewed.ID, setup.Renewed, e.liveWhatsApp(t), id)
	}
	body := []byte(strings.Replace(string(batch(change("p1", msg("wamid.RS1", "after the reset")))), `"id":"waba"`, `"id":"w1"`, 1))
	if rec := e.post(body, sign(signupApp.Secret, body)); rec.Code != http.StatusForbidden {
		t.Errorf("a delivery signed with the old secret answered %d, want 403", rec.Code)
	}
	if rec := e.post(body, sign(reset.Secret, body)); rec.Code != http.StatusOK || e.rawRows(t) != 1 {
		t.Errorf("a delivery signed with the reset secret answered %d and stored %d rows, want one stored", rec.Code, e.rawRows(t))
	}
	if sealed := e.sealedKeys(t, id); !slices.Contains(sealed, "app_id") {
		t.Errorf("the renewed number seals %v, want the signup's app id among them", sealed)
	}
}

// A reset secret leaves every number on the old one, so their deliveries fail
// until Connect with Meta again gives them the new one.
func TestConnectWithMetaAgainRenewsANumberAfterTheAppSecretIsReset(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	e.renewsWithResetSecret(t, graph, first.ID)
}

// A signup stored before signups kept their app id still has a token end.
// Only a signup records one, so the number still renews after the secret reset.
func TestASignupNumberStoredWithoutItsAppIDStillRenewsAfterTheSecretReset(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	end := firstTokenEnd(t)
	stored, _, err := e.store.ConnectWhatsApp(e.admin, capture.ConnectWhatsAppRequest{
		WABAID: "w1", PhoneNumberID: "p1", DisplayPhone: "+49 30 1234567",
		AccessToken: "biz-a", AppSecret: signupApp.Secret, TokenExpiresAt: &end, ReaderTeam: e.team,
	})
	if err != nil {
		t.Fatal(err)
	}
	if sealed := e.sealedKeys(t, stored.ID); slices.Contains(sealed, "app_id") {
		t.Fatalf("the number seals %v, want no app id as a signup before them", sealed)
	}
	e.renewsWithResetSecret(t, graph, stored.ID)
}

// A renewal records the kind of number its own signup chose, and Replace
// credentials, which pastes a token, records none.
func TestConnectWithMetaAgainRecordsTheKindItsSignupChose(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	if kind := e.listedSignupKind(t, first.ID); kind != "cloud_api" {
		t.Fatalf("the Cloud API signup lists signupKind %q, want cloud_api", kind)
	}
	graph.Tokens["biz-a2"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret, ExpiresAt: firstTokenEnd(t).AddDate(0, 0, 60)}
	graph.Codes["code-a2"] = "biz-a2"
	coexistence, err := e.store.ExchangeWhatsAppSignup(e.admin, signupApp, "code-a2", "https://crm.example/callback", true)
	if err != nil {
		t.Fatal(err)
	}

	if err := e.renew(e.admin, first.ID, coexistence); err != nil {
		t.Fatalf("renewing as a Coexistence number got %v, want it renewed", err)
	}
	if kind := e.listedSignupKind(t, first.ID); kind != "coexistence" {
		t.Errorf("after a Coexistence renewal the number lists signupKind %q, want coexistence", kind)
	}
	graph.Tokens["pasted"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret}
	if _, err := e.store.ReplaceWhatsAppCredentials(e.admin, first.ID, "pasted", signupApp.Secret, signupWebhook); err != nil {
		t.Fatal(err)
	}
	if kind := e.listedSignupKind(t, first.ID); kind != "" {
		t.Errorf("after Replace credentials the number lists signupKind %q, want none", kind)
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
