// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channels

// A disconnect archives the connection, so a second disconnect is a no-op: the
// first 204, and no audit or event row. A connection that never existed stays
// 404.

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestASecondDisconnectWritesNothing(t *testing.T) {
	for _, tc := range []struct {
		name    string
		connect func(t *testing.T) (*telegramEnv, string)
		path    string
	}{
		{"telegram bot", func(t *testing.T) (*telegramEnv, string) {
			c := setupTelegramConnected(t)
			return c, c.conn.ID.String()
		}, "/v1/channel-connections/"},
		{"telegram business", func(t *testing.T) (*telegramEnv, string) {
			c := setupTelegramConnected(t)
			runner, sub := newTelegramWorker(t, c, compose.JobRunnerConfig{})
			startTelegramWorker(t, runner)
			c.deliver(t, sub, businessUpdate{updateID: 6601, connectionID: "bc-r", ownerID: 880601, firstName: "Gus", enabled: true})
			row, ok := c.businessRow(t, "880601")
			if !ok {
				t.Fatal("the business update made no link")
			}
			return c, row.id
		}, "/v1/channel-connections/telegram-business/"},
		{"whatsapp", func(t *testing.T) (*telegramEnv, string) {
			c := setupWhatsApp(t)
			return c, c.connectNumber(t, "7101").id
		}, "/v1/channel-connections/whatsapp/"},
		{"zalo oa", func(t *testing.T) (*telegramEnv, string) {
			c := setupZalo(t)
			return c, c.connectOA(t, "9101").id
		}, "/v1/channel-connections/zalo-oa/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, id := tc.connect(t)
			if status := c.Call(t, http.MethodDelete, tc.path+id, nil, nil, nil); status != http.StatusNoContent {
				t.Fatalf("first disconnect → %d, want 204", status)
			}
			before := c.traces(t, id)
			if status := c.Call(t, http.MethodDelete, tc.path+id, nil, nil, nil); status != http.StatusNoContent {
				t.Fatalf("second disconnect → %d, want 204 as the first", status)
			}
			if after := c.traces(t, id); after != before {
				t.Errorf("the second disconnect wrote audit or event rows: %d → %d", before, after)
			}
			if status := c.Call(t, http.MethodDelete, tc.path+ids.NewV7().String(), nil, nil, nil); status != http.StatusNotFound {
				t.Errorf("disconnecting a connection that never existed → %d, want 404", status)
			}
		})
	}
}

// traces counts the audit and outbox rows that name the connection.
func (c *telegramEnv) traces(t *testing.T, id string) int {
	t.Helper()
	return c.count(t, `
		SELECT (SELECT count(*) FROM audit_log WHERE entity_id::text = $1)
		     + (SELECT count(*) FROM event_outbox WHERE envelope::text LIKE '%' || $1 || '%')`, id)
}
