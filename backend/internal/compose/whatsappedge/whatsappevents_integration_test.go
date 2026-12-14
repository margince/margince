// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package whatsappedge_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp/whatsapptest"
)

// A number's connect, credential replacement and disconnect each announce the
// change under the audit row that records it, so no consumer polls the table.
func TestEveryChangeToANumberIsAnnouncedUnderItsAuditRow(t *testing.T) {
	t.Parallel()
	e := setup(t)
	graph := withGraph(t, e)
	live := e.connectUnder(t, "p1", "old-secret", "w1")
	graph.Tokens["new"] = whatsapptest.Token{App: "app1", Accounts: []string{"w1"}, Secret: "new-secret"}
	if _, err := e.store.ReplaceWhatsAppCredentials(e.admin, live.conn.ID, "new", "new-secret", signupWebhook); err != nil {
		t.Fatal(err)
	}
	if err := e.store.DisconnectWhatsApp(e.admin, live.conn.ID); err != nil {
		t.Fatal(err)
	}

	if silent := e.count(t, `SELECT count(*) FROM audit_log a WHERE a.entity_type = 'channel_connection' AND a.entity_id = $1
		AND NOT EXISTS (SELECT 1 FROM event_outbox o WHERE (o.envelope->'trace'->>'audit_log_id')::uuid = a.id
		  AND o.envelope->>'type' = 'channel_connection.changed')`, live.conn.ID); silent != 0 {
		t.Errorf("%d audit rows of the number name no channel_connection.changed event", silent)
	}
	rows, err := e.owner.Query(context.Background(), `SELECT o.envelope->'payload'->>'change' FROM audit_log a
		JOIN event_outbox o ON (o.envelope->'trace'->>'audit_log_id')::uuid = a.id
		WHERE a.entity_id = $1 AND o.envelope->>'type' = 'channel_connection.changed' ORDER BY a.id`, live.conn.ID)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) < 3 || changes[0] != "connected" || changes[len(changes)-1] != "disconnected" ||
		!slices.Contains(changes, "updated") {
		t.Errorf("changes = %v, want connected first, an update for the new credentials, disconnected last", changes)
	}
}
