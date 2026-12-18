// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Tests with their own pool still need to pin the workspace.
func harnessDB(pool *pgxpool.Pool, ws ids.UUID) *database.DB {
	return database.BindTo(pool, ids.From[ids.WorkspaceKind](ws))
}
