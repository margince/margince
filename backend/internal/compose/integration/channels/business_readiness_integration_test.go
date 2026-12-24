// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"bytes"
	"errors"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
	"github.com/margince/margince/backend/internal/modules/capture/zalo/zalotest"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestWhatsAppCredentialsCanBeReplacedWithoutLosingWebhookVerification(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	n := c.connectNumber(t, "7011")
	var verification connectorsapi.WhatsAppConnectionCreated
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp/"+n.id+"/verification", nil, nil, &verification); status != http.StatusOK {
		t.Fatalf("read verification = %d", status)
	}
	if verification.VerifyToken != n.verify {
		t.Fatal("setup could not recover its verification token")
	}
	c.graph.Tokens["replacement-access"] = whatsapptest.Token{App: "app1", Accounts: []string{"WABA-7011"}, Secret: "replacement-secret"}
	c.graph.Numbers["WABA-7011"] = []whatsapp.PhoneNumber{{ID: "7011", DisplayPhoneNumber: "+49 30 7011"}}
	var updated connectorsapi.WhatsAppConnection
	if status := c.Call(t, http.MethodPatch, "/v1/channel-connections/whatsapp/"+n.id+"/credentials",
		integration.AnyMap{"accessToken": "replacement-access", "appSecret": "replacement-secret"}, nil, &updated); status != http.StatusOK {
		t.Fatalf("replace credentials = %d", status)
	}
	if updated.Id.String() != n.id || updated.ReaderTeamId == nil || updated.ReaderTeamId.String() != n.team {
		t.Fatalf("rotation changed the account or readers: %+v", updated)
	}
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp/"+n.id+"/verification", nil, nil, &verification); status != http.StatusOK || verification.VerifyToken != n.verify {
		t.Fatalf("rotation lost verification: status=%d token retained=%v", status, verification.VerifyToken == n.verify)
	}
	token, err := (capture.ChatCredentials{Pool: c.Pool, Vault: c.vault}).WhatsAppAccessToken(c.adminCtx(t), ids.MustParse(n.id))
	if err != nil || token != "replacement-access" {
		t.Fatalf("worker did not read the replacement token: %v", err)
	}
}

func TestBusinessCaptureReportsReceiptSeparatelyFromProcessing(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	n := c.connectNumber(t, "7012")
	read := func() connectorsapi.WhatsAppConnection {
		var connections connectorsapi.WhatsAppConnectionListResponse
		if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &connections); status != http.StatusOK || len(connections.Data) != 1 {
			t.Fatalf("list accounts = %d, %d rows", status, len(connections.Data))
		}
		return connections.Data[0]
	}
	initial := read()
	if initial.LastReceivedAt != nil || initial.LastProcessedAt != nil {
		t.Fatal("saving credentials claimed receipt or processing")
	}
	if status := c.deliverWA(t, n, waInbound(n.phoneID, "wamid.HEALTH", "qualification")); status != http.StatusOK {
		t.Fatalf("webhook = %d", status)
	}
	received := read()
	if received.LastReceivedAt == nil || received.LastProcessedAt != nil {
		t.Fatal("accepting a webhook claimed completed processing")
	}
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	awaitWA(t, sub)
	processed := read()
	if processed.LastProcessedAt == nil || processed.LastErrorClass != nil {
		t.Fatal("successful filing did not update processing health")
	}
	if _, found := c.waFiled(t, "wamid.HEALTH"); !found {
		t.Fatal("processing reported success without a filed message")
	}
}

func TestAReaderTeamCanTakeOverAnExistingBusinessAccount(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	n := c.connectNumber(t, "7013")
	team := c.readerTeam(t)
	var updated connectorsapi.WhatsAppConnection
	status := c.Call(t, http.MethodPatch, "/v1/channel-connections/whatsapp/"+n.id+"/visibility",
		integration.AnyMap{"mail_visibility": "held", "confirm": true, "readerTeamId": team.String()}, nil, &updated)
	if status != http.StatusOK {
		t.Fatalf("handover = %d", status)
	}
	if updated.Id.String() != n.id || updated.ReaderTeamId == nil || updated.ReaderTeamId.String() != team.String() {
		t.Fatalf("handover did not preserve account and move readers: %+v", updated)
	}
}

func TestATelegramBusinessAccountWithoutReplyPermissionCannotSendQuestions(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	update := businessUpdate{updateID: 6601, connectionID: "bc-read-only", ownerID: 880601, firstName: "Gio", enabled: true}
	raw := bytes.Replace(update.body(t), []byte(`"is_enabled":true`), []byte(`"is_enabled":true,"rights":{"can_reply":false}`), 1)
	c.api.hold(raw)
	c.pollNow(t, sub, update.updateID+1)
	row, found := c.businessRow(t, "880601")
	if !found {
		t.Fatal("business account was not received")
	}
	account, err := c.channelStore().ApproveBusinessConnection(c.adminCtx(t), ids.MustParse(row.id), c.readerTeam(t))
	if err != nil {
		t.Fatal(err)
	}
	if account.CanAskColleagues == nil || *account.CanAskColleagues {
		t.Fatal("approval lost the reported reply restriction")
	}
	senders := capture.ChatSenders{DB: c.DB(), Vault: c.vault}
	if _, _, err := senders.For(c.adminCtx(t), "telegram_business", ids.MustParse(row.id)); !errors.Is(err, capture.ErrNoConnection) {
		t.Fatalf("read-only account resolved a sender: %v", err)
	}
}

func TestErasingOneZaloCustomerDoesNotReachTheSameUserIDUnderAnotherOA(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	a, b := c.connectOA(t, "7021"), c.connectOA(t, "7022")
	c.deliverZalo(t, a, zaloInbound(a.oaID, "scoped-a", "customer A"))
	awaitZalo(t, sub)
	c.deliverZalo(t, b, zaloInbound(b.oaID, "scoped-b", "customer B"))
	awaitZalo(t, sub)
	first, found := c.zaloFiled(t, "scoped-a")
	if !found {
		t.Fatal("first customer missing")
	}
	second, found := c.zaloFiled(t, "scoped-b")
	if !found || first.contact == second.contact {
		t.Fatal("account-scoped user IDs resolved to one customer")
	}
	if count := c.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id=$1 AND contact_id=$2`, first.id, first.contact); count == 0 {
		t.Fatal("scoped sender was not bound on its participant row")
	}
	if _, err := c.Owner.Exec(c.adminCtx(t), `UPDATE activity_participant SET contact_id=NULL WHERE activity_id=$1 AND contact_id=$2`, first.id, first.contact); err != nil {
		t.Fatal(err)
	}
	if _, err := contacts.NewStore(c.DB()).WithSenderStamp(activities.StampProvenSendersTx).RepairContactCohort(c.eraserCtx(t), ids.From[ids.ContactKind](ids.MustParse(first.contact))); err != nil {
		t.Fatal(err)
	}
	if count := c.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id=$1 AND contact_id=$2`, first.id, first.contact); count == 0 {
		t.Fatal("another OA blocked scoped participant repair")
	}
	subject := ids.MustParse(first.contact)
	pkg, err := privacy.AssembleSAR(c.eraserCtx(t), c.DB(), ids.From[ids.ContactKind](subject))
	if err != nil {
		t.Fatal(err)
	}
	if len(pkg.RawCapture) != 1 {
		t.Fatalf("access export included %d originals, want only this OA", len(pkg.RawCapture))
	}
	if err := compose.ComposedEraser(c.Pool, nil).EraseContact(c.eraserCtx(t), subject, "test"); err != nil {
		t.Fatal(err)
	}
	if count := c.count(t, `SELECT count(*) FROM activity_participant WHERE contact_id=$1 OR (activity_id=$2 AND channel_user_id IS NOT NULL)`, first.contact, first.id); count != 0 {
		t.Fatal("erasure retained the scoped sender participant")
	}
	if count := c.count(t, `SELECT count(*) FROM activity_participant WHERE activity_id=$1 AND contact_id=$2`, second.id, second.contact); count == 0 {
		t.Fatal("erasure scrubbed the other OA participant")
	}
	if count := c.zaloRaw(t); count != 1 {
		t.Fatalf("erasure left %d originals, want the other OA's original", count)
	}
	if count := c.count(t, `SELECT count(*) FROM contact_channel_identity WHERE contact_id=$1 AND archived_at IS NULL`, second.contact); count != 1 {
		t.Fatal("erasure removed the other customer's identity")
	}
	c.deliverZalo(t, b, zaloInbound(b.oaID, "scoped-b-next", "still captured"))
	awaitZalo(t, sub)
	next, found := c.zaloFiled(t, "scoped-b-next")
	if !found || next.contact != second.contact {
		t.Fatal("erasure suppressed or rerouted the other OA's customer")
	}
}

func TestZaloCredentialsCanBeReplacedWithoutChangingTheOAOrReaders(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	oa := c.connectOA(t, "7033")
	c.zaloGrants.Grant(zalotest.Grant{OAID: oa.oaID, AppID: zaloAppID, AppSecret: "replacement-app-secret"}, "replacement-access", "replacement-refresh")
	var updated connectorsapi.ZaloOAConnection
	if status := c.Call(t, http.MethodPatch, "/v1/channel-connections/zalo-oa/"+oa.id+"/credentials", integration.AnyMap{
		"accessToken": "replacement-access", "refreshToken": "replacement-refresh", "appSecret": "replacement-app-secret", "oaSecretKey": "replacement-oa-secret",
	}, nil, &updated); status != http.StatusOK {
		t.Fatalf("replace Zalo credentials = %d", status)
	}
	if updated.Id.String() != oa.id || updated.ReaderTeamId == nil || updated.ReaderTeamId.String() != oa.team {
		t.Fatal("rotation changed the OA or readers")
	}
	body := zaloInbound(oa.oaID, "after-rotation", "qualification")
	if status := c.deliverZalo(t, oa, body); status != http.StatusForbidden {
		t.Fatalf("old webhook credential = %d", status)
	}
	oa.secret = "replacement-oa-secret"
	if status := c.deliverZalo(t, oa, body); status != http.StatusOK {
		t.Fatalf("new webhook credential = %d", status)
	}
}
