// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"fmt"
	"strconv"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

// replaceDuringPoll replaces the bot's token, for the same bot, while the first
// ask of a poll still waits on Telegram.
func replaceDuringPoll(t *testing.T, e *integration.Env, vault keyvault.Vault, api *telegramPollFakeAPI, conn capture.ChannelConnection) {
	t.Helper()
	botID, err := strconv.ParseInt(conn.ChannelID, 10, 64)
	if err != nil {
		t.Fatalf("reading the bot id %q: %v", conn.ChannelID, err)
	}
	var once sync.Once
	api.onGetUpdates = func() {
		once.Do(func() { replaceTestTelegramBot(t, e, vault, conn.ID, botID, "same_bot_new_token") })
	}
}

// A poll of the old token must not call the new token polled. Nothing has read
// Telegram with the new one yet, so the setup would go on too soon.
func TestAPollOfAReplacedTokenDoesNotCallTheNewOnePolled(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	vault := keyvault.NewMemory()
	api := &telegramPollFakeAPI{bot: telegram.Bot{ID: 92000131, Username: "race_bot"}}
	conn := connectTestTelegramBot(t, e, vault, api, 92000131, "race_bot")
	replaceDuringPoll(t, e, vault, api, conn)

	if err := runOnePoll(t, newTestPollWorker(e, vault, api, ambientPollInserter(t, e)), e.WS, conn); err != nil {
		t.Fatalf("the poll of the old token: %v", err)
	}
	if polled, _ := telegramStoredPollTimes(t, e, conn); polled {
		t.Fatal("the new token reads as polled after a poll of the old one")
	}
}

// Telegram refusing the old token says nothing about the new one, so the new
// token stays in the poll rotation.
func TestARefusedOldTokenDoesNotParkTheNewOne(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	vault := keyvault.NewMemory()
	api := &telegramPollFakeAPI{
		bot:      telegram.Bot{ID: 92000141, Username: "revoked_race_bot"},
		failWith: fmt.Errorf("telegram: getUpdates: Unauthorized: %w", telegram.ErrTokenRejected),
	}
	conn := connectTestTelegramBot(t, e, vault, api, 92000141, "revoked_race_bot")
	replaceDuringPoll(t, e, vault, api, conn)

	if err := runOnePoll(t, newTestPollWorker(e, vault, api, ambientPollInserter(t, e)), e.WS, conn); err != nil {
		t.Fatalf("the refused poll of the old token: %v", err)
	}
	if status := telegramConnectionStatus(t, e, conn); status != "connected" {
		t.Fatalf("status = %q after Telegram refused the replaced token, want connected", status)
	}
}
