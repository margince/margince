// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activities

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestDealPreviewLoadsOnlyVisiblePageBodies(t *testing.T) {
	t.Parallel()
	e := setupSend(t)
	first, second := e.seedDeal(t, "Proposal"), e.seedDeal(t, "Renewal")
	reader := e.as(principal.RowScopeAll)
	actor, ok := principal.Actor(reader)
	if !ok {
		t.Fatal("missing reader")
	}
	actor.Permissions.Objects["deal"] = principal.ObjectGrant{Read: true}
	store := e.store(nil)
	logCall := func(hour int, deals ...ids.UUID) ids.UUID {
		t.Helper()
		at := time.Date(2026, 1, 8, hour, 0, 0, 0, time.UTC)
		in := LogActivityInput{Kind: "call", Subject: new("Pricing"), Source: "manual", OccurredAt: &at}
		for _, id := range deals {
			in.Links = append(in.Links, ActivityLinkInput{EntityType: "deal", EntityID: id})
		}
		row, _, err := store.LogActivity(reader, in)
		if err != nil {
			t.Fatal(err)
		}
		return ids.UUID(row.Id)
	}
	old := logCall(8, second)
	shared := logCall(9, first, second)
	latest := logCall(10, first)
	err := database.WithSnapshot(reader, e.pool, func(ctx context.Context) error {
		return database.WithTx(ctx, e.pool, func(tx pgx.Tx) error {
			in := ListActivitiesInput{Kinds: []string{"call"}, Limit: new(1), AuthorsOnly: true}
			found, err := readAdmittedDealRows(ctx, tx, []ids.UUID{first, second}, in, 1)
			if err != nil {
				return err
			}
			if !slices.Equal(found.byDeal[first], []ids.UUID{latest, shared}) || !slices.Equal(found.byDeal[second], []ids.UUID{shared, old}) {
				t.Fatalf("lost the extra ID needed to mark a truncated page: %v", found.byDeal)
			}
			if len(found.rows) != 2 || ids.UUID(found.rows[latest].Id) != latest || ids.UUID(found.rows[shared].Id) != shared {
				t.Errorf("loaded %d activities, want only the first on each deal", len(found.rows))
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}
