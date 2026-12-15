// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

// The 60-day token of Embedded Signup, over a real Postgres with Meta faked.
// The connect keeps when Meta ends the token. From two weeks before then the
// number counts in System health and on Home, and from then on as refused.
// Connect with Meta again renews the same connection.

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

var (
	firstTokenEndOnce sync.Once
	firstTokenEndAt   time.Time
)

// firstTokenEnd is when Meta ends business A's first token, 60 days after the
// run's instant. Every test in the package reads the same instant.
func firstTokenEnd(t testing.TB) time.Time {
	t.Helper()
	firstTokenEndOnce.Do(func() { firstTokenEndAt = clocktest.Now(t).AddDate(0, 0, 60).Truncate(time.Second) })
	return firstTokenEndAt
}

// withExpiringSignup is withSignup with Meta ending business A's token at
// firstTokenEnd, as the 60-day Embedded Signup configuration does.
func withExpiringSignup(t *testing.T, e *env) *whatsapptest.Graph {
	t.Helper()
	graph := withSignup(t, e)
	token := graph.Tokens["biz-a"]
	token.ExpiresAt = firstTokenEnd(t)
	graph.Tokens["biz-a"] = token
	return graph
}

func (e *env) connectBySignup(t *testing.T) (capture.WhatsAppConnection, string) {
	t.Helper()
	conn, verifyToken, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, e.signupGrant(t, "code-a"),
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", ReaderTeam: e.team}, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	return conn, verifyToken
}

// healthReader is the admin with System health's own grant.
func (e *env) healthReader(t *testing.T) context.Context {
	t.Helper()
	admin, ok := principal.Actor(e.admin)
	if !ok {
		t.Fatal("the admin context has no actor")
	}
	objects := maps.Clone(admin.Permissions.Objects)
	objects["job_health"] = principal.ObjectGrant{Read: true}
	admin.Permissions.Objects = objects
	return principal.WithActor(e.admin, admin)
}

// concernsAt reads, as System health does at now, the concern each messaging
// account counts under.
func (e *env) concernsAt(t *testing.T, now time.Time) map[ids.UUID]string {
	t.Helper()
	ctx := e.healthReader(t)
	got := map[ids.UUID]string{}
	if err := e.db.Tx(ctx, func(tx pgx.Tx) error {
		concerns, err := capture.MessagingAccountConcernsTx(ctx, tx, now)
		for _, c := range concerns {
			got[c.ConnectionID] = c.Concern
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return got
}

// homeListsAt reports whether Home's System issues, read with its clock at
// now, list the connection.
func (e *env) homeListsAt(t *testing.T, now time.Time, id ids.UUID) bool {
	t.Helper()
	home := attention.WorkspaceHealthStores{DB: e.db, Now: func() time.Time { return now }}
	issues, err := home.OthersCapture(e.healthReader(t))
	if err != nil {
		t.Fatal(err)
	}
	return slices.ContainsFunc(issues, func(c attention.WorkspaceCapture) bool { return c.ConnectionID == id })
}

func TestASignupKeepsWhenMetaEndsTheTokenAndWarnsTwoWeeksAhead(t *testing.T) {
	t.Parallel()
	e := setup(t)
	withExpiringSignup(t, e)
	conn, _ := e.connectBySignup(t)

	if conn.TokenExpiresAt == nil || !conn.TokenExpiresAt.Equal(firstTokenEnd(t)) {
		t.Fatalf("the connection keeps expiry %v, want Meta's %v", conn.TokenExpiresAt, firstTokenEnd(t))
	}
	listed, err := e.store.ListWhatsAppConnections(e.admin)
	if err != nil || len(listed) != 1 || listed[0].TokenExpiresAt == nil || !listed[0].TokenExpiresAt.Equal(firstTokenEnd(t)) {
		t.Fatalf("the number list reads %+v, %v; want the number with Meta's expiry", listed, err)
	}
	warnFrom := firstTokenEnd(t).Add(-capture.WhatsAppTokenWarnWithin)
	for _, tc := range []struct {
		name string
		now  time.Time
		want string
	}{
		{"a day before the warning", warnFrom.Add(-24 * time.Hour), ""},
		{"the warning's first day", warnFrom, capture.MessagingTokenExpiring},
		{"past the token's end", firstTokenEnd(t).Add(time.Minute), capture.MessagingTokenRefused},
	} {
		if got := e.concernsAt(t, tc.now)[conn.ID]; got != tc.want {
			t.Errorf("System health %s: %q, want %q", tc.name, got, tc.want)
		}
		if listed := e.homeListsAt(t, tc.now, conn.ID); listed != (tc.want != "") {
			t.Errorf("Home %s lists the number: %v, want %v", tc.name, listed, tc.want != "")
		}
	}
}

func TestANumberConnectedByHandHasNoExpiryAndNeverWarns(t *testing.T) {
	t.Parallel()
	e := setup(t)
	withGraph(t, e)
	conn, _, _, err := e.store.VerifyAndConnectWhatsApp(e.admin, verifiedRequest(e, "p1", "tok"))
	if err != nil {
		t.Fatal(err)
	}
	if conn.TokenExpiresAt != nil {
		t.Errorf("a number connected with a pasted token keeps expiry %v, want none", conn.TokenExpiresAt)
	}
	if got := e.concernsAt(t, firstTokenEnd(t).AddDate(5, 0, 0))[conn.ID]; got != "" {
		t.Errorf("five years on, the number counts under %q, want nothing", got)
	}
}

// Replace credentials pastes a permanent system-user token, so the signup's
// expiry no longer describes the token the number holds.
func TestReplacingASignupNumbersCredentialsDropsItsExpiry(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	graph.Tokens["pasted"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret}
	conn, _ := e.connectBySignup(t)

	replaced, err := e.store.ReplaceWhatsAppCredentials(e.admin, conn.ID, "pasted", signupApp.Secret, signupWebhook)
	if err != nil {
		t.Fatal(err)
	}
	if replaced.TokenExpiresAt != nil {
		t.Errorf("after Replace credentials the number keeps expiry %v, want none", replaced.TokenExpiresAt)
	}
	if sealed := e.sealedKeys(t, conn.ID); slices.Contains(sealed, "app_id") {
		t.Errorf("after Replace credentials the number seals %v, want no signup app id: it counts as entered by hand", sealed)
	}
}

func TestConnectWithMetaAgainRenewsTheSameConnection(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, verifyToken := e.connectBySignup(t)
	pin, _ := graph.Registration("p1")
	body := []byte(strings.Replace(string(batch(change("p1", msg("wamid.R1", "before")))), `"id":"waba"`, `"id":"w1"`, 1))
	if rec := e.post(body, sign(signupApp.Secret, body)); e.rawRows(t) != 1 {
		t.Fatalf("the first token's delivery answered %d and stored %d rows, want one", rec.Code, e.rawRows(t))
	}
	expired := graph.Tokens["biz-a"]
	expired.Expired = true
	graph.Tokens["biz-a"] = expired
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, first.ID, signupWebhook); setupCode(err) != capture.SetupTokenRejected {
		t.Fatalf("checking the ended token got %v, want Meta's refusal", err)
	}

	secondTokenEnd := firstTokenEnd(t).AddDate(0, 0, 60)
	graph.Tokens["biz-a2"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret, ExpiresAt: secondTokenEnd}
	graph.Codes["code-a2"] = "biz-a2"
	grant := e.signupGrant(t, "code-a2")
	numbers, err := e.store.WhatsAppSignupNumbers(e.admin, signupApp, grant)
	if err != nil {
		t.Fatal(err)
	}
	if at := slices.IndexFunc(numbers, func(n capture.WhatsAppSignupNumber) bool { return n.Number.ID == "p1" }); at < 0 ||
		numbers[at].Connection == nil || *numbers[at].Connection != first.ID {
		t.Fatalf("the signup's numbers %+v do not name p1's live connection %s", numbers, first.ID)
	}
	renewed, renewedVerify, setup, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", RenewsConnection: first.ID}, signupWebhook)
	if err != nil {
		t.Fatalf("Connect with Meta again got %v, want the number renewed", err)
	}

	if renewed.ID != first.ID || renewed.SeatID == nil || *renewed.SeatID != *first.SeatID || e.liveWhatsApp(t) != 1 {
		t.Errorf("renewed connection %s on seat %v (%d live), want %s on seat %v and no second row",
			renewed.ID, renewed.SeatID, e.liveWhatsApp(t), first.ID, *first.SeatID)
	}
	if renewed.Status != "connected" || renewed.TokenExpiresAt == nil || !renewed.TokenExpiresAt.Equal(secondTokenEnd) || !setup.Renewed {
		t.Errorf("renewed %s with expiry %v (renewed %v), want connected until %v", renewed.Status, renewed.TokenExpiresAt, setup.Renewed, secondTokenEnd)
	}
	if now, _ := graph.Registration("p1"); now != pin || renewedVerify != verifyToken {
		t.Errorf("the renewal registered PIN %q over %q or changed the verify token", now, pin)
	}
	if e.rawRows(t) != 1 {
		t.Errorf("the renewal left %d stored messages, want the one filed before", e.rawRows(t))
	}
	if _, _, err := e.store.CheckWhatsAppSetup(e.admin, renewed.ID, signupWebhook); err != nil {
		t.Errorf("checking the renewed number got %v, want Meta to accept the new token", err)
	}
	if got := e.concernsAt(t, firstTokenEnd(t).Add(time.Hour))[renewed.ID]; got != "" {
		t.Errorf("past the first token's end the renewed number counts under %q, want nothing", got)
	}
}

// Meta is asked before the token is replaced, so a renewal Meta refuses
// leaves the number on the token and expiry it had.
func TestARefusedRenewalLeavesTheNumberOnItsOldToken(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withExpiringSignup(t, e)
	first, _ := e.connectBySignup(t)
	before := e.connectionState(t, first.ID)
	graph.Tokens["biz-a2"] = whatsapptest.Token{App: signupApp.ID, Accounts: []string{"w1"}, Secret: signupApp.Secret, ExpiresAt: firstTokenEnd(t).AddDate(0, 0, 60)}
	graph.Codes["code-a2"] = "biz-a2"
	grant := e.signupGrant(t, "code-a2")
	graph.FailSubscribe = 1

	_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, grant,
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1", RenewsConnection: first.ID}, signupWebhook)
	if setupCode(err) != capture.SetupUnreachable {
		t.Fatalf("a renewal whose subscription failed got %v, want %q", err, capture.SetupUnreachable)
	}
	if after := e.connectionState(t, first.ID); after != before {
		t.Errorf("the refused renewal changed the connection: %s before, %s after", before, after)
	}
	listed, err := e.store.ListWhatsAppConnections(e.admin)
	if err != nil || len(listed) != 1 || listed[0].TokenExpiresAt == nil || !listed[0].TokenExpiresAt.Equal(firstTokenEnd(t)) {
		t.Errorf("after the refused renewal the list reads %+v, %v; want the first token's expiry", listed, err)
	}
}

// A new number still needs the team that reads it; only a renewal keeps the
// readers it has.
func TestASignupForANewNumberStillNeedsItsReaderTeam(t *testing.T) {
	t.Parallel()
	e := setup(t)
	withExpiringSignup(t, e)
	_, _, _, err := e.store.ConnectWhatsAppSignup(e.admin, signupApp, e.signupGrant(t, "code-a"),
		capture.WhatsAppSignupRequest{WABAID: "w1", PhoneNumberID: "p1"}, signupWebhook)
	if _, ok := errors.AsType[*capture.ReaderTeamError](err); !ok {
		t.Errorf("a new number without a reader team got %v, want the reader team refusal", err)
	}
	if e.liveWhatsApp(t) != 0 {
		t.Errorf("the refused signup left %d live numbers", e.liveWhatsApp(t))
	}
}
