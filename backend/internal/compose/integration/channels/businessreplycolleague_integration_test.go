// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A business conversation whose other side is a member's own confirmed account
// takes no reply: whatever is filed there, the words would reach the colleague.

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
)

// assertColleaguesChatTakesNoReply confirms the chat's account as a member's,
// after the message was filed, and asks for a reply through every door.
func (c *telegramEnv) assertColleaguesChatTakesNoReply(t *testing.T, filed filedMessage, confirm string, args ...any) {
	t.Helper()
	c.grantConsent(t, filed.contact, "transactional")
	if offer := c.businessReplyOffer(t, filed.id); offer == nil || offer.Refusal != nil {
		t.Fatalf("a customer's chat offers %+v, want an open reply", offer)
	}
	c.exec(t, `UPDATE app_user SET `+confirm+` WHERE id = $1`, append([]any{c.admin}, args...)...)
	if offer := c.businessReplyOffer(t, filed.id); offer != nil {
		t.Errorf("a colleague's own chat offers %+v, want no reply", offer)
	}
	var refusal json.RawMessage
	status := c.Call(t, http.MethodPost, "/v1/activities/"+filed.id+"/send-message", integration.AnyMap{
		"body": replyText, "consent_purpose": "transactional",
	}, nil, &refusal)
	if status != http.StatusUnprocessableEntity || !strings.Contains(string(refusal), "conversation_capture_only") {
		t.Errorf("a reply into a colleague's own chat → %d %s, want 422 conversation_capture_only", status, refusal)
	}
	if n := c.count(t, `SELECT count(*) FROM activity WHERE direction = 'outbound' AND thread_key = $1`, filed.thread); n != 0 {
		t.Errorf("%d outbound messages staged into a colleague's chat, want none", n)
	}
}

func TestAWhatsAppChatWithAColleaguesOwnNumberTakesNoReply(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	n := c.connectNumber(t, "7181")
	c.deliverWA(t, n, waInboundAt(n.phoneID, "wamid.C1", "price for 20 seats?", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	filed, _ := c.waFiled(t, "wamid.C1")
	c.assertColleaguesChatTakesNoReply(t, filed, `chat_whatsapp_phone = $2, chat_whatsapp_verified_at = now()`, "491701234567")
	if sent := api.messages(); len(sent) != 0 {
		t.Errorf("%d messages reached Meta, want none", len(sent))
	}
}

func TestAZaloChatWithAColleaguesOwnAccountTakesNoReply(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	api := newNetworkSendAPI(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)})
	startTelegramWorker(t, runner)
	oa := c.connectOA(t, "4318826481")
	body, timestamp := zaloInboundAt(oa.oaID, "zc-1", "price for 20 seats?", clocktest.Now(t).Add(-time.Hour))
	c.deliverZaloAt(t, oa, body, timestamp)
	awaitZalo(t, sub)
	filed, _ := c.zaloFiled(t, "zc-1")
	c.assertColleaguesChatTakesNoReply(t, filed, `chat_zalo_user_id = $2, chat_zalo_oa_id = $3, chat_zalo_verified_at = now()`, zaloCustomer, oa.oaID)
	if sent := api.messages(); len(sent) != 0 {
		t.Errorf("%d messages reached Zalo, want none", len(sent))
	}
}

func TestATelegramChatWithAColleaguesOwnAccountTakesNoReply(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()})
	startTelegramWorker(t, runner)
	filed := c.askOnHeldAccount(t, sub, 880081, "bc-colleague")
	c.assertColleaguesChatTakesNoReply(t, filed, `chat_telegram_user_id = $2, chat_telegram_verified_at = now()`, "990081")
	if n := len(c.api.sentMessages()); n != 0 {
		t.Errorf("%d messages reached the Telegram API, want none", n)
	}
}

// assertStagedReplyIsParked confirms the chat's account as a member's while a
// reply waits, then runs the send job.
func (c *telegramEnv) assertStagedReplyIsParked(t *testing.T, reply string, config compose.JobRunnerConfig, sent func() int, confirm string, args ...any) {
	t.Helper()
	c.exec(t, `UPDATE app_user SET `+confirm+` WHERE id = $1`, append([]any{c.admin}, args...)...)
	runner, sub := newTelegramWorker(t, c, config)
	startTelegramWorker(t, runner)
	awaitJobKind(t, sub, compose.SendEmailArgs{}.Kind())
	if status := c.scalar(t, `SELECT status FROM comms_outbound WHERE activity_id = $1`, reply); status != "parked" {
		t.Errorf("a reply to a chat that became a colleague's own is %q, want parked", status)
	}
	if reason := c.scalar(t, `SELECT coalesce(reason, '') FROM comms_outbound WHERE activity_id = $1`, reply); deliveryreason.Code(reason) != deliveryreason.ChatWithColleague {
		t.Errorf("the reply parked with %q, want the reason that names a colleague's chat", reason)
	}
	if n := sent(); n != 0 {
		t.Errorf("%d messages reached the network, want none", n)
	}
}

func TestATelegramReplyStagedBeforeTheChatBecameAColleaguesIsNotSent(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	_, reply := c.replyStagedUnsent(t, 880091, "bc-later-colleague")
	c.assertStagedReplyIsParked(t, reply, compose.JobRunnerConfig{SendRegistry: c.sendRegistry()},
		func() int { return len(c.api.sentMessages()) },
		`chat_telegram_user_id = $2, chat_telegram_verified_at = now()`, "990091")
}

func TestAWhatsAppReplyStagedBeforeTheChatBecameAColleaguesIsNotSent(t *testing.T) {
	t.Parallel()
	c := setupWhatsApp(t)
	api := newNetworkSendAPI(t)
	config := compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)}
	runner, sub := newTelegramWorker(t, c, config)
	stop := startStoppableWorker(t, runner)
	n := c.connectNumber(t, "7191")
	c.deliverWA(t, n, waInboundAt(n.phoneID, "wamid.L1", "Is it in stock?", clocktest.Now(t).Add(-time.Hour)))
	awaitWA(t, sub)
	asked, _ := c.waFiled(t, "wamid.L1")
	c.grantConsent(t, asked.contact, "transactional")
	stop()
	c.assertStagedReplyIsParked(t, c.replyTo(t, asked), config, func() int { return len(api.messages()) },
		`chat_whatsapp_phone = $2, chat_whatsapp_verified_at = now()`, "491701234567")
}

func TestAZaloReplyStagedBeforeTheChatBecameAColleaguesIsNotSent(t *testing.T) {
	t.Parallel()
	c := setupZalo(t)
	api := newNetworkSendAPI(t)
	config := compose.JobRunnerConfig{SendRegistry: c.replyRegistry(api)}
	runner, sub := newTelegramWorker(t, c, config)
	stop := startStoppableWorker(t, runner)
	oa := c.connectOA(t, "4318826491")
	body, timestamp := zaloInboundAt(oa.oaID, "zl-1", "Is it in stock?", clocktest.Now(t).Add(-time.Hour))
	c.deliverZaloAt(t, oa, body, timestamp)
	awaitZalo(t, sub)
	asked, _ := c.zaloFiled(t, "zl-1")
	c.grantConsent(t, asked.contact, "transactional")
	stop()
	c.assertStagedReplyIsParked(t, c.replyTo(t, asked), config, func() int { return len(api.messages()) },
		`chat_zalo_user_id = $2, chat_zalo_oa_id = $3, chat_zalo_verified_at = now()`, zaloCustomer, oa.oaID)
}
