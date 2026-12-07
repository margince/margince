// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A business message can name a link whose business_connection update this side
// never read. The poll asks Telegram about that link and records it for approval;
// nothing of the message is stored before an admin approves.

import (
	"net/http"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
)

// linkAsks counts the getBusinessConnection calls Telegram answered so far.
func (c *telegramEnv) linkAsks() int {
	return len(slices.DeleteFunc(c.api.callOrder(), func(call string) bool { return call != "getBusinessConnection" }))
}

func TestAMessageOnALinkThisSideNeverSawShowsTheLinkForApproval(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	c.api.holdLink(telegram.BusinessConnection{ID: "bc-late", OwnerID: "880601", OwnerLabel: "Ivy", Enabled: true})
	first := businessMessage{updateID: 7601, messageID: 1, chatID: 990601, fromID: 990601, connection: "bc-late", text: "hello"}
	second := businessMessage{updateID: 7602, messageID: 2, chatID: 990601, fromID: 990601, connection: "bc-late", text: "anyone?"}

	c.deliverMessage(t, sub, first)
	c.deliverMessage(t, sub, second)

	row, ok := c.businessRow(t, "880601")
	if !ok {
		t.Fatal("the link the message named left no row")
	}
	if row.status != "pending_approval" || row.approved {
		t.Errorf("the looked-up link is %q (approved=%v), want pending_approval and unapproved", row.status, row.approved)
	}
	if row.parent != c.conn.ID.String() || row.channelID != "bc-late" || row.label != "Ivy" {
		t.Errorf("row = %+v, want it bound to bot %s under Telegram's link id and the owner's name", row, c.conn.ID)
	}
	if n := c.connectionAudits(t, row.id); n != 1 {
		t.Errorf("%d audit rows for the looked-up link, want 1", n)
	}
	c.assertNothingStored(t, first)
	c.assertNothingStored(t, second)
	if n := c.linkAsks(); n != 1 {
		t.Errorf("Telegram was asked about the link %d times, want once: a recorded link is known", n)
	}
}

func TestALinkTelegramDoesNotHoldIsAskedAboutOnceAndStoresNothing(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	first := businessMessage{updateID: 7611, messageID: 1, chatID: 990611, fromID: 990611, connection: "bc-gone", text: "hi"}
	second := businessMessage{updateID: 7612, messageID: 2, chatID: 990611, fromID: 990611, connection: "bc-gone", text: "hi again"}

	c.deliverMessage(t, sub, first)
	c.deliverMessage(t, sub, second)

	if n := c.count(t, `SELECT count(*) FROM channel_connection WHERE provider = 'telegram_business'`); n != 0 {
		t.Errorf("%d link rows for a link Telegram refused to name, want none", n)
	}
	c.assertNothingStored(t, first)
	c.assertNothingStored(t, second)
	if n := c.linkAsks(); n != 1 {
		t.Errorf("Telegram was asked about the refused link %d times, want once inside the interval", n)
	}
}

// A bot disconnect archives every link of the bot. An account that stays linked
// in Telegram sends no new business_connection. Its next message brings the
// link back, and the link waits for a fresh approval.
func TestABotReconnectBringsItsLinksBackForApproval(t *testing.T) {
	t.Parallel()
	c := setupTelegramConnected(t)
	runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
	startTelegramWorker(t, runner)
	link := telegram.BusinessConnection{ID: "bc-stay", OwnerID: "880621", OwnerLabel: "Uma", Enabled: true}
	c.api.holdLink(link)
	c.deliver(t, sub, businessUpdate{updateID: 7621, connectionID: link.ID, ownerID: 880621, firstName: "Uma", enabled: true})
	before, _ := c.businessRow(t, "880621")
	path := "/v1/channel-connections/telegram-business/" + before.id + "/approve"
	if status := c.Call(t, http.MethodPost, path, integration.AnyMap{"readerTeamId": c.readerTeam(t).String()}, nil, nil); status != http.StatusOK {
		t.Fatalf("approve → %d, want 200", status)
	}

	if err := c.channelStore().Disconnect(c.adminCtx(t), c.conn.ID); err != nil {
		t.Fatalf("disconnecting the bot: %v", err)
	}
	c.connectBot(t)
	m := businessMessage{updateID: 7622, messageID: 1, chatID: 990621, fromID: 990621, connection: link.ID, text: "still here"}
	c.deliverMessage(t, sub, m)

	after, ok := c.businessRow(t, "880621")
	if !ok {
		t.Fatal("the still-linked account did not come back after the bot reconnected")
	}
	if after.id == before.id || after.parent != c.conn.ID.String() {
		t.Errorf("link = %+v, want a new row on the reconnected bot %s", after, c.conn.ID)
	}
	if after.status != "pending_approval" || after.approved {
		t.Errorf("the returned link is %q (approved=%v), want it waiting for a fresh approval", after.status, after.approved)
	}
	c.assertNothingStored(t, m)
}
