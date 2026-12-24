// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"context"
	"log/slog"

	identityapi "github.com/margince/margince/backend/internal/contracts/identity"
)

// AnalyticsStartup prepares the data Analytics opens with, for the session answer.
type AnalyticsStartup func(context.Context) (*identityapi.AnalyticsStartup, error)

// WithAnalyticsStartup sets the reader of Analytics' opening data.
func (h Handlers) WithAnalyticsStartup(read AnalyticsStartup) Handlers {
	h.analyticsStartup = read
	return h
}

func (h Handlers) readAnalyticsStartup(ctx context.Context) *identityapi.AnalyticsStartup {
	out, err := h.analyticsStartup(ctx)
	if err != nil {
		// Optional preparation must not turn a valid session into an auth failure.
		// The individual screen reads still report their errors and offer retry.
		slog.WarnContext(ctx, "Analytics startup data could not be prepared", "error", err)
		return nil
	}
	return out
}
