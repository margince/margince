// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package database_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

// A lane's savepoint may ride with its first statement only when pgx will not
// prepare that statement again. Every way pgx's cache can stop holding it must
// send the savepoint first on its own, so a lane that then fails fails alone
// and the transaction around it, and the lanes after it, go on.

// laneTables numbers the tables, one per test; each test database is its own clone.
var laneTables atomic.Int64

// laneConnection is a pool of one connection, so every page runs on the
// connection whose pgx cache the test shaped, and a table only this test uses.
type laneConnection struct {
	pool  *pgxpool.Pool
	table string
}

func newLaneConnection(t *testing.T) laneConnection {
	t.Helper()
	ctx := context.Background()
	pool, err := testdb.OwnPoolWith(ctx, testdb.For(t).OwnerDSN, func(cfg *pgxpool.Config) {
		cfg.MaxConns = 1
		cfg.MinConns = 0
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	table := fmt.Sprintf("lane_cache_%d", laneTables.Add(1))
	if _, err := pool.Exec(ctx, `CREATE TABLE `+table+` (mark text)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS `+table) })
	if _, err := pool.Exec(ctx, `INSERT INTO `+table+` VALUES ('one')`); err != nil {
		t.Fatal(err)
	}
	return laneConnection{pool: pool, table: table}
}

// page runs fn on the metered snapshot of the one connection.
func (c laneConnection) page(t *testing.T, fn func(context.Context, pgx.Tx)) {
	t.Helper()
	ctx, _ := database.WithStatementMeter(context.Background())
	onSnapshot(ctx, t, c.pool, fn)
}

// lane is one lane whose only statement is the given read of the table.
func (c laneConnection) lane(ctx context.Context, tx pgx.Tx, query string) error {
	return database.WithDegradableRead(ctx, time.Second, func(ctx context.Context) error {
		rows, err := tx.Query(ctx, query)
		if err != nil {
			return err
		}
		_, err = pgx.CollectRows(rows, pgx.RowToMap)
		return err
	})
}

func (c laneConnection) readMarks() string { return `SELECT mark FROM ` + c.table + ` ORDER BY 1` }

func (c laneConnection) readAll() string { return `SELECT * FROM ` + c.table + ` ORDER BY 1` }

// warm runs the lane until its session statements and its read are in pgx's
// cache, and returns what one more lane and one read after it send.
func (c laneConnection) warm(ctx context.Context, t *testing.T, tx pgx.Tx, query string) database.StatementCost {
	t.Helper()
	for range 2 {
		if err := c.lane(ctx, tx, query); err != nil {
			t.Fatalf("a lane over a table that exists failed: %v", err)
		}
	}
	return c.costOf(ctx, t, tx, query)
}

func (c laneConnection) costOf(ctx context.Context, t *testing.T, tx pgx.Tx, query string) database.StatementCost {
	t.Helper()
	var laneErr error
	cost := exchangesOf(ctx, t, func(ctx context.Context) {
		laneErr = c.lane(ctx, tx, query)
		selectOne(ctx, t, tx)
	})
	if laneErr != nil {
		t.Fatalf("the lane failed: %v", laneErr)
	}
	return cost
}

// survives proves the transaction outlived a failed lane: it answers a read,
// a lane after it opens and reads, and a lane that fails again fails alone.
func survives(ctx context.Context, t *testing.T, tx pgx.Tx, after string) {
	t.Helper()
	selectOne(ctx, t, tx)
	if err := database.WithDegradableRead(ctx, time.Second, func(ctx context.Context) error {
		selectOne(ctx, t, tx)
		return nil
	}); err != nil {
		t.Errorf("a lane after %s failed: %v", after, err)
	}
	selectOne(ctx, t, tx)
}

func (c laneConnection) requireLaneFailsAlone(ctx context.Context, t *testing.T, tx pgx.Tx, query, after string) {
	t.Helper()
	if err := c.lane(ctx, tx, query); err == nil {
		t.Fatalf("the lane answered no error %s, want its own failure", after)
	}
	survives(ctx, t, tx, after)
}

func TestAWarmLaneSendsItsSavepointWithItsFirstRead(t *testing.T) {
	t.Parallel()
	c := newLaneConnection(t)
	c.page(t, func(ctx context.Context, tx pgx.Tx) {
		if cost := c.warm(ctx, t, tx, c.readMarks()); cost.Exchanges != 2 {
			t.Errorf("a warm lane and one read after it sent %d exchanges, want 2", cost.Exchanges)
		}
	})
}

func TestAColdLaneSendsItsSavepointFirst(t *testing.T) {
	t.Parallel()
	c := newLaneConnection(t)
	c.page(t, func(ctx context.Context, tx pgx.Tx) {
		if cost := c.costOf(ctx, t, tx, c.readMarks()); cost.Exchanges < 3 {
			t.Errorf("a cold lane and one read after it sent %d exchanges, want the savepoint on its own", cost.Exchanges)
		}
	})
}

func TestAStatementPgxEvictedFromItsCacheFailsOnlyItsLane(t *testing.T) {
	t.Parallel()
	c := newLaneConnection(t)
	c.page(t, func(ctx context.Context, tx pgx.Tx) {
		c.warm(ctx, t, tx, c.readMarks())
		for i := range tx.Conn().Config().StatementCacheCapacity + 8 {
			if _, err := tx.Exec(ctx, fmt.Sprintf(`SELECT $1::int + %d`, i), i); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE `+c.table+` RENAME TO `+c.table+`_moved`); err != nil {
			t.Fatal(err)
		}
		c.requireLaneFailsAlone(ctx, t, tx, c.readMarks(), "the statement was evicted")
	})
}

func TestAStatementPgxDroppedByDeallocateAllFailsOnlyItsLane(t *testing.T) {
	t.Parallel()
	c := newLaneConnection(t)
	c.page(t, func(ctx context.Context, tx pgx.Tx) {
		c.warm(ctx, t, tx, c.readMarks())
		if err := tx.Conn().DeallocateAll(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE `+c.table+` RENAME TO `+c.table+`_moved`); err != nil {
			t.Fatal(err)
		}
		c.requireLaneFailsAlone(ctx, t, tx, c.readMarks(), "DEALLOCATE ALL")
	})
}

// DISCARD ALL cannot run inside a transaction, so it runs on the connection
// between two pages, through pgx's own reset, which also empties its cache.
func TestAStatementPgxDroppedByDiscardAllFailsOnlyItsLane(t *testing.T) {
	t.Parallel()
	c := newLaneConnection(t)
	c.page(t, func(ctx context.Context, tx pgx.Tx) { c.warm(ctx, t, tx, c.readMarks()) })
	conn, err := c.pool.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(context.Background(), `DISCARD ALL`); err != nil {
		t.Fatal(err)
	}
	if err := conn.Conn().DeallocateAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	conn.Release()
	c.page(t, func(ctx context.Context, tx pgx.Tx) {
		if _, err := tx.Exec(ctx, `ALTER TABLE `+c.table+` RENAME TO `+c.table+`_moved`); err != nil {
			t.Fatal(err)
		}
		c.requireLaneFailsAlone(ctx, t, tx, c.readMarks(), "DISCARD ALL")
	})
}

// A schema change leaves the cached description of SELECT * out of date. The
// server refuses it when it runs, which is after the lane's savepoint, so the
// lane fails alone. pgx drops the entry then, so the next attempt prepares the
// statement again and succeeds, with the savepoint on its own exchange.
func TestAStatementWhosePlanTheSchemaChangedFailsOnlyItsLaneAndThenSucceeds(t *testing.T) {
	t.Parallel()
	c := newLaneConnection(t)
	c.page(t, func(ctx context.Context, tx pgx.Tx) {
		if cost := c.warm(ctx, t, tx, c.readAll()); cost.Exchanges != 2 {
			t.Fatalf("the warm lane sent %d exchanges, want 2, so the next one tests the shortcut", cost.Exchanges)
		}
		if _, err := tx.Exec(ctx, `ALTER TABLE `+c.table+` ADD COLUMN extra int`); err != nil {
			t.Fatal(err)
		}
		c.requireLaneFailsAlone(ctx, t, tx, c.readAll(), "the schema changed")
		if cost := c.costOf(ctx, t, tx, c.readAll()); cost.Exchanges < 3 {
			t.Errorf("the second attempt sent %d exchanges, want the savepoint on its own", cost.Exchanges)
		}
		if cost := c.costOf(ctx, t, tx, c.readAll()); cost.Exchanges != 2 {
			t.Errorf("the third attempt sent %d exchanges, want 2 once pgx holds the statement again", cost.Exchanges)
		}
	})
}
