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

// A bot connected through the API is polled at once, so its setup does not
// wait for the poll sweep.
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

	var queued int
	if err := c.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM river_job WHERE kind = $1 AND args->>'connection_id' = $2`,
		compose.TelegramPollArgs{}.Kind(), connected.ID).Scan(&queued); err != nil {
		t.Fatalf("counting the bot's poll jobs: %v", err)
	}
	if queued != 1 {
		t.Fatalf("%d telegram_poll jobs after connecting the bot, want 1", queued)
	}
}
