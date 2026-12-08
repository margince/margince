// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Only a bot Margince polls is polled at connect; the other providers push
// their events to Margince.
func TestOnlyATelegramBotIsPolledAtConnect(t *testing.T) {
	for _, tc := range []struct {
		provider string
		want     int
	}{
		{ProviderTelegram, 1},
		{"dispact", 0},
		{"whatsapp", 0},
	} {
		t.Run(tc.provider, func(t *testing.T) {
			polled := 0
			store := (&ChannelStore{}).WithPollNow(func(context.Context, pgx.Tx, ids.UUID) error {
				polled++
				return nil
			})
			if err := store.pollNowTx(context.Background(), nil, tc.provider, ids.NewV7()); err != nil {
				t.Fatalf("pollNowTx: %v", err)
			}
			if polled != tc.want {
				t.Fatalf("a %s connection queued %d polls, want %d", tc.provider, polled, tc.want)
			}
		})
	}
}

// A store with no poll composed leaves the bot to the sweep.
func TestAStoreWithoutPollNowLeavesTheBotToTheSweep(t *testing.T) {
	if err := (&ChannelStore{}).pollNowTx(context.Background(), nil, ProviderTelegram, ids.NewV7()); err != nil {
		t.Fatalf("pollNowTx with no poll composed: %v", err)
	}
}
