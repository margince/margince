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

	"github.com/margince/margince/backend/internal/compose"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

func (c *telegramEnv) whatsappEcho(t *testing.T) *time.Time {
	t.Helper()
	var list crmcontracts.WhatsAppConnectionListResponse
	if status := c.Call(t, http.MethodGet, "/v1/channel-connections/whatsapp", nil, nil, &list); status != http.StatusOK || len(list.Data) != 1 {
		t.Fatalf("listing the numbers → %d with %d rows, want 200 with one", status, len(list.Data))
	}
	return list.Data[0].LastEchoAt
}

func (c *telegramEnv) zaloEcho(t *testing.T) *time.Time {
	t.Helper()
	var list crmcontracts.ZaloOAConnectionListResponse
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
