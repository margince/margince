// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package apptest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Querier is the read surface this file needs, satisfied by *pgx.Conn,
// *pgxpool.Pool and pgx.Tx alike — the three things a suite has in hand when it
// wants to name the installation's workspace.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// InstallationWorkspaceID resolves THE installation's workspace through the
// lookup production uses, and fails the test when the fixture bootstrapped no
// company, so an assertion keyed on this id is never about a row that is not
// there.
func InstallationWorkspaceID(ctx context.Context, t *testing.T, q Querier) string {
	t.Helper()
	return InstallationWorkspaceUUID(ctx, t, q).String()
}

// InstallationWorkspaceUUID is InstallationWorkspaceID for the callers that
// hold the id as a value rather than a string.
func InstallationWorkspaceUUID(ctx context.Context, t *testing.T, q Querier) ids.UUID {
	t.Helper()
	id, ok, err := database.LiveWorkspaceOn(ctx, q)
	if err != nil {
		t.Fatalf("resolving the installation's workspace: %v", err)
	}
	if !ok {
		t.Fatal("no company exists: the fixture did not bootstrap, and every assertion keyed on this id would be about a row that is not there")
	}
	return id
}
