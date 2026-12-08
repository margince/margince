// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

import (
	"context"
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/platform/jobs"
)

// A bot connected through the API is polled at once, so its setup does not wait
// for the poll sweep. A new token while that poll waits queues no second one,
// because two polls of one bot would take each other's updates. Once the poll
// has run, a new token queues its own.
func TestABotConnectedThroughTheAPIQueuesItsFirstPoll(t *testing.T) {
	t.Parallel()
	c := setupTelegramWith(t, func(inserter *jobs.Runner, api telegram.API) []compose.Option {
		return []compose.Option{compose.WithTelegramAPIForTest(api), compose.WithTelegramPollNow(inserter)}
	})
	integration.ApplyRiverSchema(t)

	var connected struct{ ID string }
	if status := c.Call(t, http.MethodPost, "/v1/channel-connections", integration.AnyMap{
		"provider": "telegram", "botToken": telegramBotToken,
	}, nil, &connected); status != http.StatusCreated {
		t.Fatalf("connecting the bot → %d, want 201", status)
	}
	if n := c.queuedPolls(t, connected.ID); n != 1 {
		t.Fatalf("%d telegram_poll jobs after connecting the bot, want 1", n)
	}

	c.replaceToken(t, connected.ID, "8100:AAH-acceptance-second-secret")
	if n := c.queuedPolls(t, connected.ID); n != 1 {
		t.Fatalf("%d telegram_poll jobs after a new token, want the 1 still waiting", n)
	}

	if _, err := c.Pool.Exec(context.Background(),
		`UPDATE river_job SET state = 'completed', finalized_at = now() WHERE kind = $1`, compose.TelegramPollArgs{}.Kind()); err != nil {
		t.Fatalf("finishing the waiting poll: %v", err)
	}
	c.replaceToken(t, connected.ID, "8100:AAH-acceptance-third-secret")
	if n := c.queuedPolls(t, connected.ID); n != 2 {
		t.Fatalf("%d telegram_poll jobs after a new token once the poll had run, want 2", n)
	}
}

func (c *telegramEnv) replaceToken(t *testing.T, id, token string) {
	t.Helper()
	if status := c.Call(t, http.MethodPatch, "/v1/channel-connections/"+id, integration.AnyMap{"botToken": token}, nil, nil); status != http.StatusOK {
		t.Fatalf("replacing the bot's token → %d, want 200", status)
	}
}

// queuedPolls counts one connection's poll jobs. river_job is not
// workspace-scoped, so it is read off the pool.
func (c *telegramEnv) queuedPolls(t *testing.T, id string) int {
	t.Helper()
	var n int
	if err := c.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM river_job WHERE kind = $1 AND args->>'connection_id' = $2`,
		compose.TelegramPollArgs{}.Kind(), id).Scan(&n); err != nil {
		t.Fatalf("counting the bot's poll jobs: %v", err)
	}
	return n
}
