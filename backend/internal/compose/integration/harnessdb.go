// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// DB is the harness's pool bound to THIS env's workspace.
//
// Pinned rather than resolved, so a fixture that has seeded no company row yet
// still has a handle that names one.
func (e *Env) DB() *database.DB {
	return database.BindTo(e.Pool, ids.From[ids.WorkspaceKind](e.WS))
}

// harnessDB pins a pool to a workspace at Setup time, before the Env exists to
// carry it.
func harnessDB(pool *pgxpool.Pool, ws ids.UUID) *database.DB {
	return database.BindTo(pool, ids.From[ids.WorkspaceKind](ws))
}
