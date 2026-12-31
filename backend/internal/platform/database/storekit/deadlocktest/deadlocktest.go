// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package deadlocktest counts the deadlocks a test's own transactions run into, and waits for
// the moment that decides which side of one loses.
package deadlocktest

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/multitracer"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

// Count sees a deadlock that a retry goes on to hide.
type Count struct{ seen atomic.Int32 }

// Seen is how many statements of the pool Postgres aborted to break a deadlock.
func (d *Count) Seen() int32 { return d.seen.Load() }

// TraceQueryStart is the half of pgx.QueryTracer this count has no use for.
func (*Count) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

// TraceQueryEnd counts the statement when Postgres aborted it as a deadlock victim.
func (d *Count) TraceQueryEnd(_ context.Context, _ *pgx.Conn, end pgx.TraceQueryEndData) {
	if storekit.IsDeadlock(end.Err) {
		d.seen.Add(1)
	}
}

// CountingPool opens a pool on the test's own database that counts its deadlocks.
func CountingPool(t *testing.T) (*pgxpool.Pool, *Count) {
	t.Helper()
	count := &Count{}
	pool, err := testdb.OwnPoolWith(t.Context(), testdb.For(t).AppDSN, func(cfg *pgxpool.Config) {
		cfg.ConnConfig.Tracer = multitracer.New(cfg.ConnConfig.Tracer, count)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, count
}

// AwaitPastCheck returns once n sessions have waited on a lock for longer than
// deadlock_timeout. A waiter looks for a deadlock once, so a cycle that closes later aborts
// the session that closes it.
func AwaitPastCheck(t *testing.T, conn testdb.Prober, n int) {
	t.Helper()
	testdb.WaitForContention(t, nil, "", "the waiting sessions never got past their own deadlock check", func(ctx context.Context) (looked bool, err error) {
		err = conn.QueryRow(ctx, `SELECT count(DISTINCT l.pid) = $1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE a.datname = current_database() AND NOT l.granted
			  AND clock_timestamp() - l.waitstart > 1.5 * current_setting('deadlock_timeout')::interval`, n).Scan(&looked)
		return looked, err
	})
}
