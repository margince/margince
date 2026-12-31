// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testdb

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/multitracer"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// deadlockDetected is spelled here because tests of packages storekit imports use testdb,
// so storekit.IsDeadlock would close an import cycle.
const deadlockDetected = "40P01"

// DeadlockCount sees a deadlock that a retry goes on to hide.
type DeadlockCount struct{ seen atomic.Int32 }

// Seen is how many statements of the pool Postgres aborted to break a deadlock.
func (d *DeadlockCount) Seen() int32 { return d.seen.Load() }

// TraceQueryStart is the half of pgx.QueryTracer this count has no use for.
func (*DeadlockCount) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

// TraceQueryEnd counts the statement when Postgres aborted it as a deadlock victim.
func (d *DeadlockCount) TraceQueryEnd(_ context.Context, _ *pgx.Conn, end pgx.TraceQueryEndData) {
	var refused *pgconn.PgError
	if errors.As(end.Err, &refused) && refused.Code == deadlockDetected {
		d.seen.Add(1)
	}
}

// DeadlockCountingPool opens a pool on the test's own database that counts its deadlocks.
func DeadlockCountingPool(t *testing.T) (*pgxpool.Pool, *DeadlockCount) {
	t.Helper()
	count := &DeadlockCount{}
	pool, err := OwnPoolWith(t.Context(), For(t).AppDSN, func(cfg *pgxpool.Config) {
		cfg.ConnConfig.Tracer = multitracer.New(cfg.ConnConfig.Tracer, count)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, count
}

// AwaitPastDeadlockCheck returns once n sessions have waited on a lock for longer than
// deadlock_timeout. A waiter looks for a deadlock once, so a cycle that closes later aborts
// the session that closes it.
func AwaitPastDeadlockCheck(t *testing.T, conn Prober, n int) {
	t.Helper()
	WaitForContention(t, nil, "", "the waiting sessions never got past their own deadlock check", func(ctx context.Context) (looked bool, err error) {
		err = conn.QueryRow(ctx, `SELECT count(DISTINCT l.pid) = $1 FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE a.datname = current_database() AND NOT l.granted
			  AND clock_timestamp() - l.waitstart > 1.5 * current_setting('deadlock_timeout')::interval`, n).Scan(&looked)
		return looked, err
	})
}
