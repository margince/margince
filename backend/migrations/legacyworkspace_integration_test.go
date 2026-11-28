// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package migrations_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
)

// legacyWorkspaceTable gives a head database the workspace table that older
// migrations read. A test that replays one of those migrations from its file
// needs the table the file names, and head no longer has it. withRow adds the
// one live row an installation had. The table is dropped when the test ends, so
// the head catalog the next test compares against is unchanged.
func legacyWorkspaceTable(t *testing.T, conn *pgx.Conn, withRow bool) {
	t.Helper()
	ctx := context.Background()
	statements := []string{
		`CREATE TABLE IF NOT EXISTS workspace (id uuid NOT NULL DEFAULT uuidv7(), created_at timestamptz NOT NULL DEFAULT now(), archived_at timestamptz)`,
	}
	if withRow {
		statements = append(statements, `INSERT INTO workspace (id) SELECT uuidv7() WHERE NOT EXISTS (SELECT 1 FROM workspace)`)
	}
	for _, statement := range statements {
		if _, err := conn.Exec(ctx, statement); err != nil {
			t.Fatalf("giving the head database the legacy workspace table: %v", err)
		}
	}
	t.Cleanup(func() {
		if _, err := conn.Exec(context.Background(), `DROP TABLE IF EXISTS workspace`); err != nil {
			t.Errorf("removing the legacy workspace table: %v", err)
		}
	})
}
