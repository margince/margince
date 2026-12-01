// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testdb

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
)

// OwnerConn is the schema-owner connection a test and its fixtures use to seed
// or shift rows the app role could never touch. A test gets one, however often
// it and its fixtures ask, because the cluster pays to start each session. It
// is shared only while idle: one closed, or in a transaction or a query, is
// not, and the caller gets a fresh one. A test that needs a second connection
// asks FreshOwnerConn.
func OwnerConn(t testing.TB) *pgx.Conn {
	t.Helper()
	conn := sharedOwnerConn(t)
	if conn != nil && ownerConnIdle(conn) && conn.Config().Database == For(t).Name {
		return conn
	}
	return FreshOwnerConn(t)
}

// sharedOwnerConn is the test's shared connection, filled once however many
// goroutines arrive together. A goroutine that loses the race closes its own
// connection and takes the one that won.
func sharedOwnerConn(t testing.TB) *pgx.Conn {
	t.Helper()
	held, ok := ownerConns.Load(t)
	if !ok {
		conn := FreshOwnerConn(t)
		var lost bool
		if held, lost = ownerConns.LoadOrStore(t, conn); !lost {
			t.Cleanup(func() { ownerConns.Delete(t) })
			return conn
		}
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("closing an owner connection that lost the race to be shared: %v", err)
		}
	}
	shared, ok := held.(*pgx.Conn)
	if !ok {
		return nil
	}
	return shared
}

// ownerConns holds each running test's shared owner connection, keyed by its testing.TB.
var ownerConns sync.Map

// ownerConnIdle reports whether conn can be handed to the next caller: open,
// not in the middle of a query, and outside any transaction.
func ownerConnIdle(conn *pgx.Conn) bool {
	pg := conn.PgConn()
	return !conn.IsClosed() && !pg.IsBusy() && pg.TxStatus() == 'I'
}

// FreshOwnerConn opens a schema-owner connection of the test's own, closed when
// the test ends. It is never the one OwnerConn shares.
func FreshOwnerConn(t testing.TB) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), For(t).OwnerDSN)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if conn.IsClosed() {
			return
		}
		if err := conn.Close(context.Background()); err != nil {
			t.Errorf("closing owner connection: %v", err)
		}
	})
	return conn
}
