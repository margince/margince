// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A WhatsApp number or Zalo OA that comes back keeps the seat it had, and the
// seat keeps its readers. A reconnect naming another team is refused with the
// team that reads the account, so the dialog can keep it.

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestAChatAccountReconnectNamingAnotherTeamNamesTheTeamThatReadsIt(t *testing.T) {
	t.Parallel()
	for _, network := range []struct {
		name, route string
		setup       func(t *testing.T) *telegramEnv
		connect     func(t *testing.T, c *telegramEnv) (id, team string)
		body        func(c *telegramEnv, team string) integration.AnyMap
	}{
		{
			name: "whatsapp", route: "whatsapp", setup: setupWhatsApp,
			connect: func(t *testing.T, c *telegramEnv) (string, string) {
				n := c.connectNumber(t, "7001")
				return n.id, n.team
			},
			body: func(_ *telegramEnv, team string) integration.AnyMap { return waConnectBody("7001", team) },
		},
		{
			name: "zalo", route: "zalo-oa", setup: setupZalo,
			connect: func(t *testing.T, c *telegramEnv) (string, string) {
				oa := c.connectOA(t, "7002")
				return oa.id, oa.team
			},
			body: func(c *telegramEnv, team string) integration.AnyMap { return c.zaloConnectBody("7002", team) },
		},
	} {
		t.Run(network.name, func(t *testing.T) {
			c := network.setup(t)
			id, team := network.connect(t, c)
			c.disconnectConnection(t, network.route, id)

			c.assertOtherTeamRefused(t, "/v1/channel-connections/"+network.route, network.body(c, c.readerTeam(t).String()), ids.MustParse(team))

			if status := c.Call(t, http.MethodPost, "/v1/channel-connections/"+network.route, network.body(c, team), nil, nil); status != http.StatusCreated {
				t.Errorf("reconnecting with the seat's own team → %d, want 201", status)
			}
		})
	}
}
