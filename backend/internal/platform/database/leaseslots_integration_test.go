// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package database_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func twoConnectionDB(t *testing.T) (*pgxpool.Pool, *database.DB) {
	t.Helper()
	dsn := database.WithDSNParam(testdb.For(t).OwnerDSN, "pool_max_conns", "2")
	pool, err := testdb.OwnPool(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, database.BindTo(pool, ids.From[ids.WorkspaceKind](ids.NewV7()))
}

// On the smallest api pool, a second lease waits for the first instead of
// taking the connection the first one's transaction needs.
func TestASecondLeaseLeavesTheLastConnectionToTheFirstLeasesWork(t *testing.T) {
	t.Parallel()
	pool, db := twoConnectionDB(t)
	ctx := context.Background()
	held, err := db.WithWorkLease(ctx, "test", ids.NewV7(), slog.Default(), func(owned context.Context) error {
		// The wait is bounded only so a regression fails instead of hanging.
		waiting, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()
		second, got, err := database.TrySessionLease(waiting, pool, "second-lease", slog.Default())
		if second != nil {
			second.Close(ctx)
		}
		if got || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("a second lease took the last connection: held=%v err=%v", got, err)
		}
		return db.Tx(owned, func(pgx.Tx) error { return nil })
	})
	if err != nil || !held {
		t.Fatalf("first lease: held=%v err=%v", held, err)
	}
	// The first lease gave its slot back, so the next one is not kept waiting.
	next, got, err := database.TrySessionLease(ctx, pool, "next-lease", slog.Default())
	if err != nil || !got {
		t.Fatalf("a lease after the first one ended: held=%v err=%v", got, err)
	}
	next.Close(ctx)
}

// A caller with its own patience, such as a web form intake, hears busy at once
// instead of waiting out its request for a slot.
func TestALeaseWithoutSlotWaitAnswersBusyWhileTheSlotIsTaken(t *testing.T) {
	t.Parallel()
	pool, db := twoConnectionDB(t)
	ctx := context.Background()
	held, err := db.WithWorkLease(ctx, "test", ids.NewV7(), slog.Default(), func(context.Context) error {
		second, got, err := database.TrySessionLease(database.WithoutLeaseSlotWait(ctx), pool, "second-lease", slog.Default())
		if second != nil {
			second.Close(ctx)
		}
		if got || !errors.Is(err, database.ErrSessionBudgetBusy) {
			t.Fatalf("a lease without slot wait: held=%v err=%v, want busy", got, err)
		}
		return nil
	})
	if err != nil || !held {
		t.Fatalf("first lease: held=%v err=%v", held, err)
	}
}
