// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package httpserver

import (
	"context"
	"sync"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// Detached mail checks the caller again after the handler returns. Only
// the recorder waits for those checks before it reads the result.
func RecordRequestChecksForTest(ctx context.Context) (context.Context, func() auth.RecordedCall) {
	ctx, checks := auth.RecordChecksForTest(ctx)
	var sends sync.WaitGroup
	return context.WithValue(ctx, detachedSendsKey{}, &sends), func() auth.RecordedCall {
		sends.Wait()
		return checks()
	}
}
