// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
)

// OwnerConn shares a connection only while it is idle.
func OwnerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	return testworkspace.OwnerConn(t)
}

func FreshOwnerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	return testworkspace.FreshOwnerConn(t)
}
