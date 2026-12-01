// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/testdb"
)

// OwnerConn is the schema-owner session tests use to shift timestamps the app
// role's workspace-bound path could never touch. It is the one Setup seeded
// through; testdb.OwnerConn says when a caller gets a fresh one instead.
func OwnerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	return testdb.OwnerConn(t)
}

// FreshOwnerConn opens a schema-owner connection of the test's own, closed when
// the test ends. It is never the one OwnerConn shares.
func FreshOwnerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	return testdb.FreshOwnerConn(t)
}
