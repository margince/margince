// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

// A bot's setup waits for its first poll, so that poll asks Telegram to answer at
// once. It holds the long poll only once that answer is empty; every later poll
// holds it from the start.
func TestABotsFirstPollDoesNotWaitAndItsNextPollHolds(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	vault := keyvault.NewMemory()
	api := &telegramPollFakeAPI{bot: telegram.Bot{ID: 92000101, Username: "first_poll_bot"}}
	conn := connectTestTelegramBot(t, e, vault, api, 92000101, "first_poll_bot")
	worker := newTestPollWorker(e, vault, api, ambientPollInserter(t, e))

	for range 2 {
		if err := runOnePoll(t, worker, e.WS, conn); err != nil {
			t.Fatalf("poll: %v", err)
		}
	}

	if got, want := api.pollWaits(), []int{0, telegramPollTimeoutSeconds, telegramPollTimeoutSeconds}; !slices.Equal(got, want) {
		t.Fatalf("the polls asked Telegram to hold %v seconds, want %v", got, want)
	}
}

// A new token is a new bot to Margince, so its first poll does not wait either.
func TestAReplacedTokensFirstPollDoesNotWait(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	vault := keyvault.NewMemory()
	api := &telegramPollFakeAPI{bot: telegram.Bot{ID: 92000111, Username: "before_swap"}}
	conn := connectTestTelegramBot(t, e, vault, api, 92000111, "before_swap")
	worker := newTestPollWorker(e, vault, api, ambientPollInserter(t, e))
	if err := runOnePoll(t, worker, e.WS, conn); err != nil {
		t.Fatalf("the arranging poll: %v", err)
	}

	replaceTestTelegramBot(t, e, vault, conn.ID, 92000112, "after_swap")
	if err := runOnePoll(t, worker, e.WS, conn); err != nil {
		t.Fatalf("the poll after the swap: %v", err)
	}

	if got, want := api.pollWaits(), []int{0, telegramPollTimeoutSeconds, 0, telegramPollTimeoutSeconds}; !slices.Equal(got, want) {
		t.Fatalf("the polls asked Telegram to hold %v seconds, want %v", got, want)
	}
}

// Connecting a bot queues its poll in the connect's own transaction. Replacing
// its token while that poll waits queues no second one, because two polls of one
// bot would take each other's updates. Once the poll has run, a new token queues
// its own.
func TestConnectingABotQueuesItsPollOnce(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	integration.ApplyRiverSchema(t)
	vault := keyvault.NewMemory()
	inserter, err := jobs.NewInserter(e.Pool, quietTestLogger())
	if err != nil {
		t.Fatalf("NewInserter: %v", err)
	}
	api := &telegramPollFakeAPI{bot: telegram.Bot{ID: 92000121, Username: "queued_bot"}}
	store := capture.NewChannelStore(e.DB(), vault, api, quietTestLogger()).WithPollNow(telegramPollNow(inserter))
	ctx := telegramAdminContext(e.WS, e.Rep1)

	conn, err := store.Connect(ctx, capture.ConnectRequest{
		Provider: capture.ProviderTelegram, BotToken: "92000121:AAH-fixture-secret-for-queued_bot",
	})
	if err != nil {
		t.Fatalf("Connect: %v", err)
	}
	if n := queuedTelegramPolls(t, e, conn.ID.String()); n != 1 {
		t.Fatalf("%d telegram_poll jobs after connect, want 1", n)
	}

	if err := store.ReplaceToken(ctx, conn.ID, "92000121:AAH-fixture-second-secret", ""); err != nil {
		t.Fatalf("ReplaceToken: %v", err)
	}
	if n := queuedTelegramPolls(t, e, conn.ID.String()); n != 1 {
		t.Fatalf("%d telegram_poll jobs after the token was replaced, want the 1 still waiting", n)
	}

	if _, err := e.Pool.Exec(context.Background(),
		`UPDATE river_job SET state = 'completed', finalized_at = now() WHERE kind = $1`, TelegramPollArgs{}.Kind()); err != nil {
		t.Fatalf("finishing the waiting poll: %v", err)
	}
	if err := store.ReplaceToken(ctx, conn.ID, "92000121:AAH-fixture-third-secret", ""); err != nil {
		t.Fatalf("ReplaceToken after the poll ran: %v", err)
	}
	if n := queuedTelegramPolls(t, e, conn.ID.String()); n != 2 {
		t.Fatalf("%d telegram_poll jobs after a token replaced once the poll had run, want 2", n)
	}
}

// queuedTelegramPolls counts one connection's poll jobs. river_job is not
// workspace-scoped, so it is read off the pool.
func queuedTelegramPolls(t *testing.T, e *integration.Env, connectionID string) int {
	t.Helper()
	rows, err := e.Pool.Query(context.Background(),
		`SELECT id FROM river_job WHERE kind = $1 AND args->>'connection_id' = $2`,
		TelegramPollArgs{}.Kind(), connectionID)
	if err != nil {
		t.Fatalf("reading the poll jobs of connection %s: %v", connectionID, err)
	}
	queued, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatalf("collecting the poll jobs of connection %s: %v", connectionID, err)
	}
	return len(queued)
}
