// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package httpserver

import (
	"context"
	"net/http"
	"sync"

	"github.com/margince/margince/backend/internal/platform/auth"
)

// RecordRequestChecksForTest waits for mail because the sender checks
// the caller again after the handler returns.
func RecordRequestChecksForTest(ctx context.Context) (context.Context, func() auth.RecordedCall) {
	ctx, checks := auth.RecordChecksForTest(ctx)
	var sends sync.WaitGroup
	return context.WithValue(ctx, detachedSendsKey{}, &sends), func() auth.RecordedCall {
		sends.Wait()
		return checks()
	}
}

// RecordRouteChecksForTest keeps each route's checks with its request
// when several callers share a test server.
func RecordRouteChecksForTest(sink func(method, path string, call auth.RecordedCall)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, checks := RecordRequestChecksForTest(r.Context())
			next.ServeHTTP(w, r.WithContext(ctx))
			sink(r.Method, r.URL.Path, checks())
		})
	}
}
