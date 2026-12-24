// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

// Embedded Signup over a real Postgres, with Meta faked by whatsapptest. The
// number is connected before the subscription, because Meta checks this
// installation's webhook address with the connection's verify token. A failed
// step on Meta's side leaves no live number behind.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

const signupWebhook = "https://crm.example/v1/channel-events/whatsapp"

var signupApp = whatsapp.SignupApp{ID: "meta-app", Secret: "meta-app-secret", ConfigID: "cfg"}

// withSignup gives the env a fake Meta whose override check calls this
// installation's webhook route with the verify token. Business A's login code
// "code-a" trades for a token that manages account w1.
func withSignup(t *testing.T, e *env) *whatsapptest.Graph {
	t.Helper()
	graph := withGraph(t, e)
	graph.Apps[signupApp.ID] = signupApp.Secret
	graph.Tokens["biz-a"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret}
	graph.Codes["code-a"] = "biz-a"
	graph.CheckCallback = func(hook whatsapp.Webhook) bool {
		return hook.CallbackURL == signupWebhook && e.challenge(hook.VerifyToken).Code == http.StatusOK
	}
	return graph
}

func (e *env) signupGrant(t *testing.T, code string) capture.WhatsAppGrant {
	t.Helper()
	grant, err := e.store.ExchangeWhatsAppSignup(e.admin, signupApp, code, "https://crm.example/callback", false)
	if err != nil {
		t.Fatalf("exchanging %s: %v", code, err)
	}
	return grant
}

func (e *env) liveWhatsApp(t *testing.T) int {
	return e.count(t, `SELECT count(*) FROM channel_connection WHERE provider = 'whatsapp' AND archived_at IS NULL`)
}

// listedSignupKind reads the signupKind the number list answers for a
// connection, "" when it is absent.
func (e *env) listedSignupKind(t *testing.T, id ids.UUID) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/channel-connections/whatsapp", nil).WithContext(e.admin)
	capture.NewChannelHandlers(e.store).ListWhatsAppConnections(rec, req)
	var list connectorsapi.WhatsAppConnectionListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatalf("the number list answered %d %s: %v", rec.Code, rec.Body, err)
	}
	for _, listed := range list.Data {
		if listed.Id != openapi_types.UUID(id) {
			continue
		}
		if listed.SignupKind == nil {
			return ""
		}
		return string(*listed.SignupKind)
	}
	t.Fatalf("the number list %s holds no %s", rec.Body, id)
	return ""
}

// sealedKeys reads the names of the secrets sealed with a connection's webhook secrets.
func (e *env) sealedKeys(t *testing.T, id ids.UUID) []string {
	t.Helper()
	var ref string
	if err := e.owner.QueryRow(context.Background(), `SELECT events_credential_ref FROM channel_connection WHERE id = $1`, id).Scan(&ref); err != nil {
		t.Fatal(err)
	}
	raw, err := e.vault.Get(context.Background(), ids.From[ids.WorkspaceKind](e.ws), keyvault.Ref(ref))
	if err != nil {
		t.Fatal(err)
	}
	var secrets map[string]json.RawMessage
	if err := json.Unmarshal(raw, &secrets); err != nil {
		t.Fatal(err)
	}
	return slices.Sorted(maps.Keys(secrets))
}

func TestEmbeddedSignupConnectsSubscribesToThisInstallationAndRegisters(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)

	grant := e.signupGrant(t, "code-a")
	numbers, err := e.store.WhatsAppSignupNumbers(e.admin, signupApp, grant)
	if err != nil || len(numbers) != 3 || numbers[0].WABAID != "w1" {
		t.Fatalf("numbers = %+v, %v; want the three numbers of w1", numbers, err)
	}
	conn, verifyToken, setup, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p2", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	if conn.DisplayPhone != "+49 30 2" || !setup.SubscribedNow || setup.Platform != capture.PlatformCloudAPI {
		t.Errorf("connected %q with setup %+v, want Meta's display number, a new subscription and the Cloud API it registered on", conn.DisplayPhone, setup)
	}
	if hook := graph.Overrides["w1"]; hook.CallbackURL != signupWebhook || hook.VerifyToken != verifyToken {
		t.Errorf("the subscription sends w1's events to %+v, want this installation's address with the number's verify token", hook)
	}
	if kind := e.listedSignupKind(t, conn.ID); kind != "cloud_api" {
		t.Errorf("the number lists signupKind %q, want cloud_api", kind)
	}
	pin, registered := graph.Registration("p2")
	if !registered || len(pin) != 6 || strings.Trim(pin, "0123456789") != "" {
		t.Errorf("registered %v with PIN %q, want six digits", registered, pin)
	}
	if sealed := e.sealedKeys(t, conn.ID); !slices.Equal(sealed, []string{"app_id", "app_secret", "verify_token"}) {
		t.Errorf("the connection seals %v, want only the app id, the app secret and the verify token, no registration PIN", sealed)
	}
	body := []byte(strings.Replace(string(batch(change("p2", msg("wamid.ES1", "hello")))), `"id":"waba"`, `"id":"w1"`, 1))
	if rec := e.post(body, sign(signupApp.Secret, body)); rec.Code != http.StatusOK || e.rawRows(t) != 1 {
		t.Errorf("a delivery signed by the shared app answered %d and stored %d items, want one stored", rec.Code, e.rawRows(t))
	}
	if _, err := e.store.ExchangeWhatsAppSignup(e.admin, signupApp, "code-a", "https://crm.example/callback", false); setupCode(err) == "" {
		t.Errorf("a used login code was traded again: %v", err)
	}
}

func TestASignupReachesOnlyTheAccountsItsBusinessGranted(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	graph.Numbers["w2"] = []whatsapp.PhoneNumber{{ID: "q1", DisplayPhoneNumber: "+84 1"}}
	graph.Tokens["biz-b"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w2"}, Secret: signupApp.Secret}
	graph.Codes["code-b"] = "biz-b"
	graph.Tokens["other-app"] = whatsapptest.Token{App: "another-app", Accounts: []string{"w1"}, Secret: "x"}
	graph.Codes["code-other"] = "other-app"

	grantB := e.signupGrant(t, "code-b")
	for _, picked := range []capture.WhatsAppSignupRequest{
		{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team},
		{WABAID: "w2", PhoneNumberID: "p1", ReaderTeam: e.team},
	} {
		_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grantB, picked, signupWebhook)
		if code := setupCode(err); code != capture.SetupAccountNotReadable && code != capture.SetupNumberNotInAccount {
			t.Errorf("business B connecting %s/%s got %v, want a refusal", picked.WABAID, picked.PhoneNumberID, err)
		}
	}
	if _, err := e.store.ExchangeWhatsAppSignup(e.admin, signupApp, "code-other", "https://crm.example/callback", false); setupCode(err) != capture.SetupTokenRejected {
		t.Errorf("a token of another app got %v, want whatsapp_token_rejected", err)
	}
	if e.whatsappRows(t) != 0 || graph.Subscriptions("w1") != 0 {
		t.Errorf("refused signups left %d rows and %d subscription calls on w1", e.whatsappRows(t), graph.Subscriptions("w1"))
	}
}

func TestAFailedSignupStepLeavesNoLiveNumberAndTheRetryConnects(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		fail func(*whatsapptest.Graph)
		want string
	}{
		{"an unreachable subscription", func(g *whatsapptest.Graph) { g.FailSubscribe = 1 }, capture.SetupUnreachable},
		{"a webhook address Meta cannot verify", func(g *whatsapptest.Graph) {
			check := g.CheckCallback
			failed := false
			g.CheckCallback = func(hook whatsapp.Webhook) bool {
				if !failed {
					failed = true
					return false
				}
				return check(hook)
			}
		}, capture.SetupRefused},
		{"a number with a two-step PIN set elsewhere", func(g *whatsapptest.Graph) { g.FailRegister = 1 }, capture.SetupTwoStepPINSet},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			graph := withSignup(t, e)
			tc.fail(graph)
			grant := e.signupGrant(t, "code-a")
			picked := capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}

			_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook)
			if got := setupCode(err); got != tc.want {
				t.Fatalf("got %v (code %q), want %q", err, got, tc.want)
			}
			if e.liveWhatsApp(t) != 0 {
				t.Fatalf("a failed signup left %d live numbers", e.liveWhatsApp(t))
			}
			if _, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook); err != nil {
				t.Fatalf("the retry got %v, want the number connected", err)
			}
			if e.liveWhatsApp(t) != 1 {
				t.Errorf("%d live numbers after the retry, want 1", e.liveWhatsApp(t))
			}
		})
	}
}

// Two installations share one Meta app and one account. Meta keeps one
// override per account, so the second installation's signup is refused and
// the first keeps the account's events.
func TestASignupForAnAccountAnotherInstallationReceivesIsRefused(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	first := whatsapp.Webhook{CallbackURL: "https://other.example/v1/channel-events/whatsapp", VerifyToken: "other-token"}
	graph.Subscribed["w1"] = []string{signupApp.ID}
	graph.Overrides["w1"] = first
	grant := e.signupGrant(t, "code-a")
	picked := capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}

	_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook)
	if got := setupCode(err); got != capture.SetupAccountReceivedElsewhere {
		t.Fatalf("the second installation's signup got %v (code %q), want %q", err, got, capture.SetupAccountReceivedElsewhere)
	}
	if graph.Overrides["w1"] != first || graph.SubscribeCalls["w1"] != 0 {
		t.Errorf("w1 sends its events to %+v after %d subscribe calls, want the first installation's address untouched", graph.Overrides["w1"], graph.SubscribeCalls["w1"])
	}
	if _, registered := graph.Registration("p1"); registered || e.whatsappRows(t) != 0 {
		t.Errorf("a refused signup registered the number (%v) or wrote %d connections", registered, e.whatsappRows(t))
	}

	graph.Overrides["w1"] = whatsapp.Webhook{CallbackURL: signupWebhook, VerifyToken: "earlier-number"}
	if _, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook); err != nil {
		t.Errorf("a signup for an account this installation already receives got %v, want it connected", err)
	}
}

// A subscription with no override sends the account's events to the shared
// app's own callback. The account is free only when that callback is ours.
func TestASignupForAnAccountTheAppsOwnCallbackReceivesElsewhereIsRefused(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	graph.Subscribed["w1"] = []string{signupApp.ID}
	graph.AppCallbacks[signupApp.ID] = "https://other.example/v1/channel-events/whatsapp"
	grant := e.signupGrant(t, "code-a")
	picked := capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}

	_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook)
	if got := setupCode(err); got != capture.SetupAccountReceivedElsewhere {
		t.Fatalf("a signup for an account the app's own callback sends elsewhere got %v (code %q), want %q", err, got, capture.SetupAccountReceivedElsewhere)
	}
	if graph.SubscribeCalls["w1"] != 0 || e.whatsappRows(t) != 0 {
		t.Errorf("the refused signup made %d subscribe calls and wrote %d connections, want none", graph.SubscribeCalls["w1"], e.whatsappRows(t))
	}

	graph.AppCallbacks[signupApp.ID] = signupWebhook
	if _, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook); err != nil {
		t.Errorf("a signup for an account the app's own callback sends here got %v, want it connected", err)
	}
}

// Two installations can both pass the signup refusal in the same seconds, and
// the later subscription replaces the earlier one's address. The setup check
// of the earlier installation then reports the takeover and changes nothing.
func TestTheSetupCheckReportsAnAccountAnotherInstallationTookOver(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	grant := e.signupGrant(t, "code-a")
	conn, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, conn.ID, signupWebhook); err != nil {
		t.Fatalf("checking a number this installation receives got %v, want it confirmed", err)
	}
	takeover := whatsapp.Webhook{CallbackURL: "https://other.example/v1/channel-events/whatsapp", VerifyToken: "other-token"}
	graph.Overrides["w1"] = takeover
	before, subscribes := e.connectionState(t, conn.ID), graph.Subscriptions("w1")

	_, _, err = e.store.CheckWhatsAppSetup(e.admin, conn.ID, signupWebhook)
	if got := setupCode(err); got != capture.SetupAccountTakenOver {
		t.Fatalf("checking a number another installation took over got %v (code %q), want %q", err, got, capture.SetupAccountTakenOver)
	}
	if graph.Overrides["w1"] != takeover || graph.Subscriptions("w1") != subscribes {
		t.Errorf("the check changed Meta's side: events go to %+v after %d more subscribe calls, want %+v untouched",
			graph.Overrides["w1"], graph.Subscriptions("w1")-subscribes, takeover)
	}
	if after := e.connectionState(t, conn.ID); after != before {
		t.Errorf("the check changed the connection: %s before, %s after", before, after)
	}
}

// connectionState is a connection's version, archive time and audit row
// count, so a check that rewrote, archived or recreated it shows.
func (e *env) connectionState(t *testing.T, id ids.UUID) string {
	t.Helper()
	var version, audits int
	var archived *time.Time
	if err := e.owner.QueryRow(context.Background(), `SELECT version, archived_at, (SELECT count(*) FROM audit_log WHERE entity_id = $1)
		 FROM channel_connection WHERE id = $1`, id).Scan(&version, &archived, &audits); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(version, "/", archived, "/", audits)
}

func TestANumberDisconnectedAfterSignupConnectsAgainWithoutANewPIN(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	grant := e.signupGrant(t, "code-a")
	picked := capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}
	first, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	pin, _ := graph.Registration("p1")
	if err := e.store.DisconnectWhatsApp(e.admin, first.ID); err != nil {
		t.Fatal(err)
	}

	if _, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant, picked, signupWebhook); err != nil {
		t.Fatalf("reconnecting a number registered by the first signup got %v, want it connected", err)
	}
	if now, _ := graph.Registration("p1"); now != pin {
		t.Errorf("the reconnect registered PIN %q over %q, want the number left registered", now, pin)
	}
}

func TestACoexistenceSignupNeverRegistersTheNumber(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	grant, err := e.store.ExchangeWhatsAppSignup(e.admin, signupApp, "code-a", "https://crm.example/callback", true)
	if err != nil {
		t.Fatal(err)
	}
	graph.Numbers["w1"][0].PlatformType, graph.Numbers["w1"][0].IsOnBizApp = "CLOUD_API", true
	conn, _, setup, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	if kind := e.listedSignupKind(t, conn.ID); kind != "coexistence" {
		t.Errorf("the number lists signupKind %q, want coexistence", kind)
	}
	if setup.Platform != capture.PlatformCoexistence {
		t.Errorf("the number reads as %q, want %q from Meta's is_on_biz_app", setup.Platform, capture.PlatformCoexistence)
	}
	if _, registered := graph.Registration("p1"); registered {
		t.Error("a number kept in the WhatsApp Business app was registered for the Cloud API")
	}
	if graph.Overrides["w1"].CallbackURL != signupWebhook {
		t.Errorf("the coexistence subscription sends events to %q, want this installation", graph.Overrides["w1"].CallbackURL)
	}
}

// Meta sends the replies typed in the WhatsApp Business app only to an app
// whose webhook takes smb_message_echoes. Without it a Coexistence number
// captures the customer's side alone, so its check fails and names the field.
// A Cloud API number has no app to type in, and passes.
func TestTheSetupCheckOfACoexistenceNumberFailsUntilTheAppTakesAppReplies(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	graph.AppFields[signupApp.ID] = []string{"messages"}
	conn, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, e.signupGrant(t, "code-a"),
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	if _, setup, err := e.store.CheckWhatsAppSetup(e.admin, conn.ID, signupWebhook); err != nil || setup.Platform != capture.PlatformCloudAPI {
		t.Fatalf("checking a Cloud API number whose app takes messages only got %+v, %v; want it confirmed", setup, err)
	}

	graph.Numbers["w1"][0].IsOnBizApp = true
	before := e.connectionState(t, conn.ID)
	_, _, err = e.store.CheckWhatsAppSetup(e.admin, conn.ID, signupWebhook)
	if got := setupCode(err); got != capture.SetupEchoesOff {
		t.Fatalf("checking a Coexistence number whose app takes no app replies got %v (code %q), want %q", err, got, capture.SetupEchoesOff)
	}
	if after := e.connectionState(t, conn.ID); after != before {
		t.Errorf("the failed check changed the connection: %s before, %s after", before, after)
	}

	graph.AppFields[signupApp.ID] = []string{"messages", "smb_message_echoes"}
	if _, setup, err := e.store.CheckWhatsAppSetup(e.admin, conn.ID, signupWebhook); err != nil || setup.Platform != capture.PlatformCoexistence {
		t.Errorf("checking a Coexistence number whose app takes app replies got %+v, %v; want it confirmed as Coexistence", setup, err)
	}
}

func TestARepCannotRunASignup(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withSignup(t, e)
	if _, err := e.store.ExchangeWhatsAppSignup(e.rep, signupApp, "code-a", "https://crm.example/callback", false); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's code exchange got %v, want a permission denial", err)
	}
	grant := e.signupGrant(t, "code-a")
	if _, err := e.store.WhatsAppSignupNumbers(e.rep, signupApp, grant); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's number list got %v, want a permission denial", err)
	}
	if _, _, _, err := e.store.ConnectWhatsAppSignup(e.rep, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's connect got %v, want a permission denial", err)
	}
	if e.whatsappRows(t) != 0 || graph.Subscriptions("w1") != 0 {
		t.Errorf("a rep's signup left %d rows and %d subscription calls", e.whatsappRows(t), graph.Subscriptions("w1"))
	}
}

// Without a credential store neither the token nor the PIN could be sealed. The
// code is not spent and Meta is never asked to subscribe; listing numbers stores
// nothing and still answers.
func TestASignupWithoutACredentialStoreSpendsNoCodeAndSubscribesNothing(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.store = capture.NewChannelStore(e.db, nil, telegram.NewAPI(nil, ""), nil)
	graph := withSignup(t, e)
	grant := capture.WhatsAppGrant{Token: "biz-a", Accounts: []string{"w1"}}

	if _, err := e.store.ExchangeWhatsAppSignup(e.admin, signupApp, "code-a", "https://crm.example/callback", false); !errors.Is(err, capture.ErrChannelWiringIncomplete) {
		t.Errorf("a code exchange with no credential store got %v, want the wiring refusal", err)
	}
	if _, unspent := graph.Codes["code-a"]; !unspent {
		t.Error("the refused exchange spent the login code on Meta")
	}
	if numbers, err := e.store.WhatsAppSignupNumbers(e.admin, signupApp, grant); err != nil || len(numbers) != 3 {
		t.Errorf("a number list with no credential store got %v, %v; want the account's three numbers", numbers, err)
	}
	if _, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook); !errors.Is(err, capture.ErrChannelWiringIncomplete) {
		t.Errorf("a signup connect with no credential store got %v, want the wiring refusal", err)
	}
	if e.whatsappRows(t) != 0 || graph.Subscriptions("w1") != 0 {
		t.Errorf("the refused signup left %d rows and %d subscription calls", e.whatsappRows(t), graph.Subscriptions("w1"))
	}
}
