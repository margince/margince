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

func DrainDataTask(ctx context.Context, t *testing.T, engine *datatask.Engine, now *time.Time, stop func() bool) {
	t.Helper()
	testworkspace.DrainDataTask(ctx, t, engine, now, stop)
}
