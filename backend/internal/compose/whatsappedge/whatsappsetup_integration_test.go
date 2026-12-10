// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

// The admin's Verify and connect over a real Postgres, with Meta's Graph API
// faked by whatsapptest. A refused step writes nothing, and the subscription
// is made once per account. A check changes a live number only on Meta's
// verdict on its token.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// withGraph gives the env's store a fake Meta. Account w1 holds three numbers
// over two pages, and token "tok" of app "app1" reads w1.
func withGraph(t *testing.T, e *env) *whatsapptest.Graph {
	t.Helper()
	graph, client := whatsapptest.New(t)
	graph.Tokens["tok"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: "app-secret"}
	graph.Numbers["w1"] = []whatsapp.PhoneNumber{
		{ID: "p1", DisplayPhoneNumber: "+49 30 1"}, {ID: "p2", DisplayPhoneNumber: "+49 30 2"}, {ID: "p3", DisplayPhoneNumber: "+49 30 3"},
	}
	e.store = e.store.WithWhatsAppGraph(client)
	return graph
}

func verifiedRequest(e *env, phone, token string) capture.ConnectWhatsAppRequest {
	return capture.ConnectWhatsAppRequest{
		WABAID: "w1", PhoneNumberID: phone, DisplayPhone: "typed by hand", AccessToken: token, AppSecret: "app-secret", ReaderTeam: e.team,
	}
}

func setupCode(err error) string {
	if refused, ok := errors.AsType[*capture.WhatsAppSetupError](err); ok {
		return refused.Code
	}
	return ""
}

func (e *env) whatsappRows(t *testing.T) int {
	return e.count(t, `SELECT count(*) FROM channel_connection WHERE provider = 'whatsapp'`)
}

func TestVerifyAndConnectSubscribesOnceForTwoNumbersOfOneAccount(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)

	numbers, err := e.store.LookupWhatsAppNumbers(e.admin, "w1", "tok")
	if err != nil || len(numbers) != 3 {
		t.Fatalf("lookup = %v, %v; want the three numbers of both pages", numbers, err)
	}
	conn, verify, first, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p3", "tok"))
	if err != nil {
		t.Fatal(err)
	}
	if !first.SubscribedNow || conn.DisplayPhone != "+49 30 3" || verify == "" {
		t.Errorf("first number: subscribed now %v, display %q, verify token %q; want a new subscription and Meta's display number",
			first.SubscribedNow, conn.DisplayPhone, verify)
	}
	if first.Platform != capture.PlatformNeither {
		t.Errorf("a number Meta lists on no platform reads as %q, want %q", first.Platform, capture.PlatformNeither)
	}
	graph.Numbers["w1"][0].PlatformType, graph.Numbers["w1"][0].IsOnBizApp = "CLOUD_API", true
	_, _, second, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p1", "tok"))
	if err != nil {
		t.Fatal(err)
	}
	if second.Platform != capture.PlatformCoexistence {
		t.Errorf("a Cloud API number in the WhatsApp Business app reads as %q, want %q", second.Platform, capture.PlatformCoexistence)
	}
	if second.SubscribedNow || graph.Subscriptions("w1") != 1 {
		t.Errorf("second number: subscribed now %v after %d subscription calls, want the first subscription reused",
			second.SubscribedNow, graph.Subscriptions("w1"))
	}
	if e.whatsappRows(t) != 2 {
		t.Errorf("%d connections, want 2", e.whatsappRows(t))
	}
	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p1", "tok")); !errors.Is(err, apperrors.ErrConflict) {
		t.Errorf("connecting p1 again got %v, want a conflict and no second connection", err)
	}
}

func TestARepCannotUseTheSetupActions(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p2", "app-secret", "w1")

	if _, err := e.store.LookupWhatsAppNumbers(e.rep, "w1", "tok"); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's lookup got %v, want a permission denial", err)
	}
	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.rep, verifiedRequest(e, "p1", "tok")); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's verify and connect got %v, want a permission denial", err)
	}
	if _, _, err := e.store.CheckWhatsAppSetup(e.rep, live.conn.ID, signupWebhook); !errors.Is(err, apperrors.ErrPermissionDenied) {
		t.Errorf("a rep's setup check got %v, want a permission denial", err)
	}
	if graph.Subscriptions("w1") != 0 || e.whatsappRows(t) != 1 {
		t.Errorf("refused calls reached Meta %d times and left %d connections", graph.Subscriptions("w1"), e.whatsappRows(t))
	}
}

func TestARefusedSetupStepWritesNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, phone string
		token       whatsapptest.Token
		want        string
	}{
		{"a number of another account", "p9", whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: "app-secret"}, capture.SetupNumberNotInAccount},
		{"an expired token", "p1", whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: true}, capture.SetupTokenRejected},
		{"a token without the management permission", "p1", whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, NoManagement: true}, capture.SetupPermissionMissing},
		{"a token of another business", "p1", whatsapptest.Token{App: "app1", Accounts: []string{"w2"}, Secret: "app-secret"}, capture.SetupAccountNotReadable},
		{"an app secret of another app", "p1", whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: "another-apps-secret"}, capture.SetupAppSecretMismatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			graph := withGraph(t, e)
			graph.Tokens["case"] = tc.token

			_, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, tc.phone, "case"))
			if got := setupCode(err); got != tc.want {
				t.Errorf("got %v (code %q), want code %q", err, got, tc.want)
			}
			if e.whatsappRows(t) != 0 || e.vault.(interface{ Count() int }).Count() != 0 {
				t.Errorf("a refused setup left %d connections and %d sealed secrets", e.whatsappRows(t), e.vault.(interface{ Count() int }).Count())
			}
		})
	}
}

func TestAFailedSubscriptionIsRetriedWithoutDuplicates(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	graph.FailSubscribe = 1

	_, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p1", "tok"))
	if setupCode(err) != capture.SetupUnreachable {
		t.Fatalf("an unreachable subscription got %v, want %s", err, capture.SetupUnreachable)
	}
	if e.whatsappRows(t) != 0 {
		t.Fatalf("a failed subscription left %d connections", e.whatsappRows(t))
	}
	if _, _, setup, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p1", "tok")); err != nil || !setup.SubscribedNow {
		t.Fatalf("the retry got %+v, %v; want a connected number with a new subscription", setup, err)
	}
	if calls := graph.Subscriptions("w1"); calls != 2 || e.whatsappRows(t) != 1 {
		t.Errorf("after the retry: %d subscription calls and %d connections, want the failed call, one retry and one connection", calls, e.whatsappRows(t))
	}

	graph.IgnoreSubscribe = true
	graph.Numbers["w1"] = append(graph.Numbers["w1"], whatsapp.PhoneNumber{ID: "p4"})
	graph.Subscribed["w1"] = nil
	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p4", "tok")); setupCode(err) != capture.SetupSubscriptionUnconfirmed {
		t.Errorf("a subscription Meta does not list got %v, want whatsapp_subscription_unconfirmed", err)
	}
}

// liveRow is the connection's status and its audit count, read as the owner.
func (e *env) liveRow(t *testing.T, id ids.UUID) (string, int) {
	t.Helper()
	var status string
	var audits int
	if err := e.owner.QueryRow(context.Background(), `SELECT status, (SELECT count(*) FROM audit_log WHERE entity_id = $1)
		 FROM channel_connection WHERE id = $1`, id).Scan(&status, &audits); err != nil {
		t.Fatal(err)
	}
	return status, audits
}

func TestACheckChangesALiveConnectionOnlyOnMetasTokenVerdict(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p2", "app-secret-live", "w1")
	graph.Tokens["EAAG-token-p2"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: live.secret}
	graph.CheckCallback = func(hook whatsapp.Webhook) bool { return e.challenge(hook.VerifyToken).Code == http.StatusOK }
	_, audits := e.liveRow(t, live.conn.ID)

	_, setup, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook)
	if err != nil || !setup.SubscribedNow || setup.Number.ID != "p2" {
		t.Fatalf("checking a hand-connected number got %+v, %v; want it verified and the missing subscription made", setup, err)
	}
	if hook := graph.Overrides["w1"]; hook.CallbackURL != signupWebhook || hook.VerifyToken != live.verifyToken {
		t.Errorf("the check subscribed with %+v, want this installation's address and the number's verify token", hook)
	}

	numbers := graph.Numbers["w1"]
	graph.Numbers["w1"] = []whatsapp.PhoneNumber{numbers[0]}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); setupCode(err) != capture.SetupNumberNotInAccount {
		t.Errorf("a check of a number Meta no longer lists got %v, want %s", err, capture.SetupNumberNotInAccount)
	}
	graph.Numbers["w1"] = numbers
	if status, after := e.liveRow(t, live.conn.ID); status != "connected" || after != audits {
		t.Errorf("checks that Meta's token verdict did not fail left status %q and %d audit rows, want connected and %d", status, after, audits)
	}

	graph.Tokens["EAAG-token-p2"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: true, Secret: live.secret}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); setupCode(err) != capture.SetupTokenRejected {
		t.Errorf("a check with an expired token got %v, want whatsapp_token_rejected", err)
	}
	if status, after := e.liveRow(t, live.conn.ID); status != "reauth_required" || after != audits+1 {
		t.Errorf("a refused token left status %q and %d audit rows, want reauth_required and one audit row more than %d", status, after, audits)
	}
	body := []byte(strings.Replace(string(batch(change("p2", msg("wamid.LIVE", "still here")))), `"id":"waba"`, `"id":"w1"`, 1))
	if rec := e.post(body, sign(live.secret, body)); rec.Code != http.StatusOK || e.rawRows(t) != 1 {
		t.Errorf("after a refused token the number answered %d and stored %d items, want text still received", rec.Code, e.rawRows(t))
	}

	graph.Tokens["EAAG-token-p2"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: live.secret}
	graph.Numbers["w1"] = []whatsapp.PhoneNumber{numbers[0]}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); setupCode(err) != capture.SetupNumberNotInAccount {
		t.Errorf("a check whose token Meta accepts and whose number it no longer lists got %v, want %s", err, capture.SetupNumberNotInAccount)
	}
	if status, after := e.liveRow(t, live.conn.ID); status != "connected" || after != audits+2 {
		t.Errorf("a token Meta accepted before a later step failed left status %q and %d audit rows, want connected and two audit rows more than %d", status, after, audits)
	}

	graph.Numbers["w1"] = numbers
	conn, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook)
	if err != nil || conn.Status != "connected" {
		t.Fatalf("a check Meta accepts again got %q, %v; want the number connected", conn.Status, err)
	}
	if status, after := e.liveRow(t, live.conn.ID); status != "connected" || after != audits+2 {
		t.Errorf("a passing check left status %q and %d audit rows, want connected and no audit row more than %d", status, after, audits+2)
	}
}

// A replacement made while a check waits on Meta is newer than the check's
// verdict, so the verdict leaves the row to the replacement.
func TestATokenVerdictLeavesARowWhoseTokenWasReplacedDuringTheCheck(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p2", "app-secret-live", "w1")
	graph.Tokens["EAAG-token-p2"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: true, Secret: live.secret}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); setupCode(err) != capture.SetupTokenRejected {
		t.Fatalf("a check with an expired token got %v, want whatsapp_token_rejected", err)
	}
	graph.Tokens["EAAG-token-p2"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: live.secret}
	graph.CheckCallback = func(whatsapp.Webhook) bool {
		if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET credential_ref = 'replaced-meanwhile' WHERE id = $1`, live.conn.ID); err != nil {
			t.Error(err)
		}
		return true
	}

	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); err != nil {
		t.Fatalf("the check got %v, want Meta's acceptance", err)
	}
	if status, _ := e.liveRow(t, live.conn.ID); status != "reauth_required" {
		t.Errorf("a verdict on a replaced token set status %q, want reauth_required left for the replacement", status)
	}
}

// Two checks of one token can overlap. A verdict written while a check ran is
// newer than that check's verdict, which then writes nothing.
func TestAnOlderTokenVerdictNeverOverwritesANewerOne(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, newer string
		expired     bool
	}{
		{name: "an acceptance after a newer refusal", newer: "reauth_required"},
		{name: "a refusal after a newer acceptance", newer: "connected", expired: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := setup(t)
			graph := withGraph(t, e)
			live := e.connectUnder(t, "p3", "app-secret-live", "w1")
			graph.Tokens["EAAG-token-p3"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: tc.expired, Secret: live.secret}
			if tc.newer == "connected" {
				if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET status = 'reauth_required' WHERE id = $1`, live.conn.ID); err != nil {
					t.Fatal(err)
				}
			}
			graph.BeforeCall = func() {
				if _, err := e.owner.Exec(context.Background(), `UPDATE channel_connection SET status = $2 WHERE id = $1`, live.conn.ID, tc.newer); err != nil {
					t.Error(err)
				}
			}

			_, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook)
			if tc.expired != (setupCode(err) == capture.SetupTokenRejected) {
				t.Fatalf("the check got %v", err)
			}
			if status, _ := e.liveRow(t, live.conn.ID); status != tc.newer {
				t.Errorf("the older verdict set status %q, want the newer %q kept", status, tc.newer)
			}
		})
	}
}

// A second check of the number would race the first one's verdict, so it is
// refused while the first waits on Meta.
func TestASecondCheckOfANumberWaitsForTheFirst(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p2", "app-secret-live", "w1")
	graph.Tokens["EAAG-token-p2"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: live.secret}
	var second error
	asked := false
	graph.BeforeCall = func() {
		if !asked {
			asked = true
			_, _, second = e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook)
		}
	}

	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); err != nil {
		t.Fatalf("the first check got %v, want Meta's acceptance", err)
	}
	if !errors.Is(second, apperrors.ErrConflict) {
		t.Errorf("a check during another got %v, want ErrConflict", second)
	}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); err != nil {
		t.Errorf("a check after the first got %v, want it to run", err)
	}
}

// A check whose lease ended while it waited on Meta may have been overtaken by
// a newer check, so its verdict changes nothing.
func TestACheckThatLostItsLeaseRecordsNoVerdict(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p5", "app-secret-live", "w1")
	graph.Tokens["EAAG-token-p5"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Expired: true, Secret: live.secret}
	lease := "capture:whatsapp_check:" + e.ws.String() + ":" + live.conn.ID.String()
	graph.BeforeCall = func() {
		// The timeout waits for the session to exit, so its locks are gone before the verdict.
		var ended *bool
		if err := e.owner.QueryRow(context.Background(), `SELECT bool_and(pg_terminate_backend(pid, 5000)) FROM pg_locks
 WHERE locktype = 'advisory' AND granted AND objsubid = 1
 AND ((classid::bigint << 32) | (objid::bigint & 4294967295)) = hashtextextended($1, 0)`, lease).Scan(&ended); err != nil || ended == nil || !*ended {
			t.Errorf("ending the check's lease session got %v, %v; want it ended", ended, err)
		}
	}

	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, live.conn.ID, signupWebhook); setupCode(err) != capture.SetupTokenRejected {
		t.Fatalf("the check got %v, want Meta's refusal reported", err)
	}
	if status, _ := e.liveRow(t, live.conn.ID); status != "connected" {
		t.Errorf("a check without its lease set status %q, want connected left alone", status)
	}
}

// One Meta app serves every company that onboards through it, so two numbers
// of two businesses verify with the same app secret. Each item still files only
// under the number and account it was connected with.
func TestASharedAppSecretFilesEachItemUnderItsOwnBusinessOnly(t *testing.T) {
	t.Parallel()
	e := setup(t)
	first := e.connectUnder(t, "pa", "shared-app-secret", "wa")
	second := e.connectUnder(t, "pb", "shared-app-secret", "wb")
	crossed := `{"object":"whatsapp_business_account","entry":[` +
		`{"id":"wa","changes":[` + change(second.phoneID, msg("wamid.X1", "b's number under a's account")) + `]},` +
		`{"id":"wb","changes":[` + change(second.phoneID, msg("wamid.B1", "b's own")) + `]}]}`
	body := []byte(crossed)

	if rec := e.post(body, sign(first.secret, body)); rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if got := e.count(t, `SELECT count(*) FROM river_job WHERE kind = 'whatsapp_ingest' AND args->>'connection_id' = $1`, second.conn.ID.String()); got != 1 {
		t.Errorf("%d jobs for the second business's number, want only its own item", got)
	}
	if got := e.count(t, `SELECT count(*) FROM river_job WHERE kind = 'whatsapp_ingest' AND args->>'connection_id' = $1`, first.conn.ID.String()); got != 0 {
		t.Errorf("%d jobs filed under the first business, want none", got)
	}
	if e.rawRows(t) != 1 {
		t.Errorf("stored %d items, want 1: the item naming another business's account is dropped", e.rawRows(t))
	}
}

func TestALocalRefusalReachesMetaNever(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	e.connectUnder(t, "p2", "app-secret", "w1")
	noTeam := verifiedRequest(e, "p1", "tok")
	noTeam.ReaderTeam = ids.Nil
	noSecret := verifiedRequest(e, "p1", "tok")
	noSecret.AppSecret = " "

	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, noTeam); err == nil {
		t.Error("a connect with no reader team was accepted")
	}
	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, noSecret); !errors.Is(err, apperrors.ErrInvalidArgument) {
		t.Errorf("a connect with a blank app secret got %v, want invalid argument", err)
	}
	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p2", "tok")); !errors.Is(err, apperrors.ErrConflict) {
		t.Errorf("connecting a live number again got %v, want a conflict", err)
	}
	if calls := graph.Subscriptions("w1"); calls != 0 {
		t.Errorf("refused connects made %d subscription calls on Meta, want none", calls)
	}
}

// An installation with no credential store could not seal the token, so the
// connect is refused before Meta is asked to subscribe the app.
func TestAConnectWithoutACredentialStoreReachesMetaNever(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.store = capture.NewChannelStore(e.db, nil, telegram.NewAPI(nil, ""), nil)
	graph := withGraph(t, e)

	if _, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p1", "tok")); !errors.Is(err, capture.ErrChannelWiringIncomplete) {
		t.Errorf("a connect with no credential store got %v, want the wiring refusal", err)
	}
	if calls := graph.Subscriptions("w1"); calls != 0 {
		t.Errorf("the refused connect made %d subscription calls on Meta, want none", calls)
	}
}

// The number lookup stores nothing, so it answers without a credential store.
func TestANumberLookupNeedsNoCredentialStore(t *testing.T) {
	t.Parallel()
	e := setup(t)
	e.store = capture.NewChannelStore(e.db, nil, telegram.NewAPI(nil, ""), nil)
	withGraph(t, e)

	if numbers, err := e.store.LookupWhatsAppNumbers(e.admin, "w1", "tok"); err != nil || len(numbers) != 3 {
		t.Errorf("a lookup with no credential store got %v, %v; want the account's three numbers", numbers, err)
	}
}
