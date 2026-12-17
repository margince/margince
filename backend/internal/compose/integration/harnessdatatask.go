// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	"github.com/margince/margince/backend/internal/platform/datatask"
)

// RunDataTask is Env.RunDataTask for the search fixture's database.
func (e *SearchEnv) RunDataTask(ctx context.Context, t *testing.T, task datatask.Task) {
	t.Helper()
	e.RunDataTaskUntil(ctx, t, task, nil)
}

// RunDataTaskUntil is Env.RunDataTaskUntil for the search fixture's database.
func (e *SearchEnv) RunDataTaskUntil(ctx context.Context, t *testing.T, task datatask.Task, stop func() bool) {
	t.Helper()
	ws := testworkspace.Fixture{Pool: e.Pool}
	ws.RunDataTaskUntil(ctx, t, task, stop)
}

func DrainDataTask(ctx context.Context, t *testing.T, engine *datatask.Engine, now *time.Time, stop func() bool) {
	t.Helper()
	testworkspace.DrainDataTask(ctx, t, engine, now, stop)
}
