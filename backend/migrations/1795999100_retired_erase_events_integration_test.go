// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/dbmigrate"
	kevents "github.com/margince/margince/backend/internal/shared/kernel/events"
	"github.com/margince/margince/backend/migrations"
)

// A subscription stored before company.erased and deal.erased left the
// contract keeps its other events and a savable list. One that named only the
// retired events is archived and paused, because an empty list is refused.
func TestTheRetiredEraseEventsLeaveStoredSubscriptions(t *testing.T) {
	t.Parallel()
	ownerDSN, _ := dsns(t)
	conn := connect(t, ownerDSN)
	resetSchema(t, conn)
	ctx := context.Background()

	core, err := migrations.CoreHistory()
	if err != nil {
		t.Fatalf("loading core: %v", err)
	}
	through := namespaceThroughVersion(t, core, "1795999100")
	if _, err := dbmigrate.Up(ctx, conn, through); err != nil {
		t.Fatalf("up: %v", err)
	}
	if _, err := dbmigrate.Down(ctx, conn, through, 1); err != nil {
		t.Fatalf("down: %v", err)
	}

	owner := seedAppUserForConnection(t, conn, "hook@retired.example")
	mixed := seedSubscription(t, conn, owner, "{deal.created,deal.erased,company.erased}")
	only := seedSubscription(t, conn, owner, "{company.erased,deal.erased}")
	clean := seedSubscription(t, conn, owner, "{deal.created}")

	if _, err := dbmigrate.Up(ctx, conn, core); err != nil {
		t.Fatalf("migrating back up: %v", err)
	}

	if got := subscriptionEvents(t, conn, mixed); !slices.Equal(got, []string{"deal.created"}) {
		t.Errorf("mixed subscription events = %v, want [deal.created]", got)
	}
	if got := subscriptionEvents(t, conn, clean); !slices.Equal(got, []string{"deal.created"}) {
		t.Errorf("untouched subscription events = %v, want [deal.created]", got)
	}
	for _, id := range []string{mixed, clean} {
		for _, e := range subscriptionEvents(t, conn, id) {
			if !slices.Contains(kevents.Types(), e) {
				t.Errorf("event %q left on a live subscription is not in the catalog, so its next save would be refused", e)
			}
		}
	}
	var archived bool
	var state string
	if err := conn.QueryRow(ctx, `SELECT archived_at IS NOT NULL, state FROM webhook_subscription WHERE id = $1`, only).
		Scan(&archived, &state); err != nil {
		t.Fatal(err)
	}
	if !archived || state != "paused" {
		t.Errorf("a subscription of only retired events: archived %v, state %q, want archived and paused", archived, state)
	}
	var live bool
	if err := conn.QueryRow(ctx, `SELECT archived_at IS NULL FROM webhook_subscription WHERE id = $1`, clean).Scan(&live); err != nil || !live {
		t.Errorf("an untouched subscription was archived: live %v, err %v", live, err)
	}
}

func seedSubscription(t *testing.T, conn *pgx.Conn, owner, events string) string {
	t.Helper()
	return scalar(t, conn, `INSERT INTO webhook_subscription (owner_id, target_url, event_types, signing_secret_ref)
		VALUES ($1, 'https://hook.example/in', $2::text[], 'ref') RETURNING id`, owner, events)
}

func subscriptionEvents(t *testing.T, conn *pgx.Conn, id string) []string {
	t.Helper()
	var out []string
	if err := conn.QueryRow(context.Background(), `SELECT event_types FROM webhook_subscription WHERE id = $1`, id).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}
