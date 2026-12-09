// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package capture

// The Zalo row counts its batches of held colleague forwards. A held batch was
// asked about or still can be. An expired one cannot: Zalo's reply window to
// the colleague closed first, or Zalo refused every question about it.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	capturemod "github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/modules/capture/zalo"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// channelAdmin is an admin who may read and change the company's accounts.
func channelAdmin() context.Context {
	user := ids.NewV7()
	return principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalHuman, ID: "human:" + user.String(), UserID: user, SeatType: principal.SeatFull,
		Permissions: principal.Permissions{
			RowScope: principal.RowScopeAll,
			Objects:  map[string]principal.ObjectGrant{"channel_connection": {Read: true, Update: true}},
		},
	})
}

func (c *clarifyCase) zaloBatches() (held, expired int) {
	c.t.Helper()
	store := capturemod.NewChannelStore(compose.InstallationDB(c.e.Pool), c.n.vault, telegram.NewAPI(nil, ""), nil)
	conns, err := store.ListZaloOAConnections(channelAdmin())
	if err != nil {
		c.t.Fatal(err)
	}
	for _, conn := range conns {
		if conn.ID == c.n.connection {
			return conn.HeldColleagueBatches(), conn.ExpiredColleagueBatches()
		}
	}
	c.t.Fatalf("the Zalo account %s is not listed", c.n.connection)
	return 0, 0
}

func TestTheZaloRowCountsItsHeldAndExpiredColleagueBatches(t *testing.T) {
	t.Parallel()
	eachClarifyNetwork(t, func(t *testing.T, c *clarifyCase) {
		if held, expired := c.zaloBatches(); held != 0 || expired != 0 {
			t.Fatalf("before any forward: %d held, %d expired, want none", held, expired)
		}
		asked := c.forward("f1", "price?")
		c.settle(asked)
		c.sweep()
		if n := len(c.n.provider2.messages()); n != 1 {
			t.Fatalf("questions sent = %d, want the one about the first batch", n)
		}
		late := c.forwardAt("f2", "the old one", clocktest.Now(t).Add(-zalo.ReplyWindow-time.Hour))
		c.settle(late)
		c.sweep()
		if n := len(c.n.provider2.messages()); n != 1 {
			t.Fatalf("questions sent = %d, want none about a batch past the reply window", n)
		}
		if held, expired := c.zaloBatches(); held != 1 || expired != 1 {
			t.Errorf("with one asked and one late batch: %d held, %d expired, want 1 and 1", held, expired)
		}
		refused := c.forwardAt("f3", "and this", clocktest.Now(t).Add(-time.Hour))
		c.settle(refused)
		c.n.provider2.fail = func(int) (int, string) { return c.n.refuse(0) }
		c.sweep()
		c.n.provider2.fail = nil
		if held, expired := c.zaloBatches(); held != 1 || expired != 2 {
			t.Errorf("with a batch whose question Zalo refused: %d held, %d expired, want 1 and 2", held, expired)
		}
		if err := c.reply("r1", c.n.askID(1), "[contacts]", c.n.card); !errors.Is(err, capturemod.ErrChatMessageConsumed) {
			t.Fatalf("filing the answer = %v, want it consumed", err)
		}
		if held, expired := c.zaloBatches(); held != 0 || expired != 2 {
			t.Errorf("after the colleague answered the question: %d held, %d expired, want 0 and 2", held, expired)
		}
	}, "zalo")
}
