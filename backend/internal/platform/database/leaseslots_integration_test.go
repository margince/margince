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
}

// Two lease holders that each open a transaction both finish on two
// connections: the second waits for the first lease's slot.
func TestTwoConcurrentLeaseHoldersBothFinishOnTwoConnections(t *testing.T) {
	t.Parallel()
	_, db := twoConnectionDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	first := make(chan struct{})
	results := make(chan error, 2)
	run := func(signal chan struct{}) {
		held, err := db.WithWorkLease(ctx, "test", ids.NewV7(), slog.Default(), func(owned context.Context) error {
			if signal != nil {
				close(signal)
			}
			return db.Tx(owned, func(pgx.Tx) error { return nil })
		})
		if err == nil && !held {
			err = errors.New("lease not held")
		}
		results <- err
	}
	go run(first)
	<-first
	go run(nil)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("a lease holder did not finish: %v", err)
		}
	}
}
