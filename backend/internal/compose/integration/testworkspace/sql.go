// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testworkspace

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
)

// WsExec seeds a state the application cannot produce through its writers.
func (e *Fixture) WsExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if err := e.WsExecErr(t, sql, args...); err != nil {
		t.Fatalf("setup exec: %v", err)
	}
}

// WsExecErr lets a test check which constraint refused a statement.
func (e *Fixture) WsExecErr(t *testing.T, sql string, args ...any) error {
	t.Helper()
	ctx := context.Background()
	return database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, sql, args...)
		return err
	})
}

// WsCount returns a scalar count in a workspace-bound transaction.
func (e *Fixture) WsCount(t *testing.T, sql string, args ...any) int {
	t.Helper()
	ctx := context.Background()
	var n int
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, sql, args...).Scan(&n)
	}); err != nil {
		t.Fatalf("count query: %v", err)
	}
	return n
}

// WsScalar reads back a value the writer did not return.
func (e *Fixture) WsScalar(t *testing.T, sql string, args ...any) string {
	t.Helper()
	ctx := context.Background()
	var out string
	if err := database.WithTx(ctx, e.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, sql, args...).Scan(&out)
	}); err != nil {
		t.Fatalf("scalar query: %v", err)
	}
	return out
}
