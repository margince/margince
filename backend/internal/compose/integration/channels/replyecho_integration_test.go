// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// The last step of Add customer channel asks for a reply from the provider's
// app and waits for the account's lastEchoAt to move. A customer's message
// never moves it; the app reply the provider sends back does.

import (
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	connectorsapi "github.com/margince/margince/backend/internal/contracts/connectors"
	"github.com/margince/margince/backend/internal/platform/database"
)

// whatsappEchoes answers each listed number's lastEchoAt by its id.
func (c *telegramEnv) whatsappEchoes(t *testing.T) map[string]*time.Time {
	t.Helper()
	var list connectorsapi.WhatsAppConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &list); status != http.StatusOK {
		t.Fatalf("listing the numbers → %d, want 200", status)
	}
	echoes := map[string]*time.Time{}
	for _, number := range list.Data {
		echoes[number.Id.String()] = number.LastEchoAt
	}
	return echoes
}

func (c *telegramEnv) whatsappEcho(t *testing.T) *time.Time {
	t.Helper()
	echoes := c.whatsappEchoes(t)
	if len(echoes) != 1 {
		t.Fatalf("listing the numbers gave %d rows, want one", len(echoes))
	}
	for _, at := range echoes {
		return at
	}
	return nil
}

func (c *telegramEnv) zaloEcho(t *testing.T) *time.Time {
	t.Helper()
	var list connectorsapi.ZaloOAConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/zalo-oa", nil, nil, &list); status != http.StatusOK || len(list.Data) != 1 {
		t.Fatalf("listing the Official Accounts → %d with %d rows, want 200 with one", status, len(list.Data))
	}
	return list.Data[0].LastEchoAt
}

func TestAWhatsAppNumberReportsTheBusinessAppReplyItFiledAndNotTheCustomersMessage(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7301")

	c.deliverWA(t, n, waInbound(n.phoneID, "wamid.E-IN", "Is it in stock?"))
	awaitWA(t, sub)
	if got := c.whatsappEcho(t); got != nil {
		t.Fatalf("lastEchoAt = %v after a customer's message, want none", got)
	}
	c.deliverWA(t, n, waEcho(n.phoneID, "wamid.E-OUT", "Yes, shipping Monday."))
	awaitWA(t, sub)
	// waEcho stamps the reply 1764000400, the second Meta says it was sent.
	if got, want := c.whatsappEcho(t), time.Unix(1764000400, 0); got == nil || !got.Equal(want) {
		t.Errorf("lastEchoAt = %v after the Business app's reply, want %v", got, want)
	}
}

func TestAZaloOAReportsTheOAAdminReplyItFiledAndNotTheCustomersMessage(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	oa := c.connectOA(t, "9301")

	c.deliverZalo(t, oa, zaloInbound(oa.oaID, "msg-e-in", "Is it in stock?"))
	awaitZalo(t, sub)
	if got := c.zaloEcho(t); got != nil {
		t.Fatalf("lastEchoAt = %v after a customer's message, want none", got)
	}
	c.deliverZalo(t, oa, zaloOutbound(oa.oaID, "msg-e-out", "Yes, shipping Monday."))
	awaitZalo(t, sub)
	sent, err := strconv.ParseInt(zaloTimestamp, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := c.zaloEcho(t), time.UnixMilli(sent); got == nil || !got.Equal(want) {
		t.Errorf("lastEchoAt = %v after the OA Admin reply, want %v", got, want)
	}
}

// The echo time is the account's own: another number's reply leaves it alone,
// and archiving the reply it came from never moves it back.
func TestAnAppReplyMovesOnlyItsOwnNumbersEchoAndArchivingItKeepsTheTime(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	first, second := c.connectNumber(t, "7311"), c.connectNumber(t, "7312")

	c.deliverWA(t, first, waEcho(first.phoneID, "wamid.E-FIRST", "Yes, shipping Monday."))
	awaitWA(t, sub)
	want := time.Unix(1764000400, 0)
	echoes := c.whatsappEchoes(t)
	if got := echoes[first.id]; got == nil || !got.Equal(want) {
		t.Errorf("the replying number's lastEchoAt = %v, want %v", got, want)
	}
	if got := echoes[second.id]; got != nil {
		t.Errorf("the other number's lastEchoAt = %v, want none", got)
	}

	// An older reply filed late is no newer echo.
	c.deliverWA(t, first, waChange("smb_message_echoes", first.phoneID, waAda, "message_echoes",
		`{"from":"15550001111","to":"491701234567","id":"wamid.E-OLD","timestamp":"1764000100","type":"text","text":{"body":"Earlier"}}`))
	awaitWA(t, sub)
	if got := c.whatsappEchoes(t)[first.id]; got == nil || !got.Equal(want) {
		t.Errorf("lastEchoAt = %v after an older reply was filed, want it kept at %v", got, want)
	}

	filed, ok := c.waFiled(t, "wamid.E-FIRST")
	if !ok {
		t.Fatal("the reply was not filed")
	}
	if status := c.Call(t, http.MethodDelete, "/v1/activities/"+filed.id, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("archiving the reply → %d, want 200", status)
	}
	if got := c.whatsappEchoes(t)[first.id]; got == nil || !got.Equal(want) {
		t.Errorf("lastEchoAt = %v after the reply was archived, want it kept at %v", got, want)
	}
}

// Margince writes into a number's chats only to a colleague who verified their
// own WhatsApp, and the echo of that message is consumed, never filed.
func TestTheEchoOfAMessageToAColleagueIsNoAppReply(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7321")
	if err := database.WithTx(c.adminCtx(t), c.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(c.adminCtx(t), `UPDATE app_user SET chat_whatsapp_phone = '491701234567', chat_whatsapp_verified_at = now() WHERE id = $1`, c.admin)
		return err
	}); err != nil {
		t.Fatalf("verifying the colleague's WhatsApp: %v", err)
	}

	c.deliverWA(t, n, waEcho(n.phoneID, "wamid.E-ASK", "Who wrote this?"))
	awaitWA(t, sub)
	if _, filed := c.waFiled(t, "wamid.E-ASK"); filed {
		t.Fatal("the echo of a message to a colleague was filed")
	}
	if got := c.whatsappEcho(t); got != nil {
		t.Errorf("lastEchoAt = %v after the echo of a message to a colleague, want none", got)
	}
}
