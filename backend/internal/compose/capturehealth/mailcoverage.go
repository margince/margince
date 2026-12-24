// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capturehealth

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/compose/mailcoverage"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
)

// Registry supplies connection health reads without a capture sink or vault.
func Registry(db *database.DB) *capture.Registry {
	return capture.NewRegistry(db, nil, nil, nil)
}

// MailCoverage reads the providers registered for email capture.
func MailCoverage(db *database.DB) mailcoverage.Reader {
	registry := Registry(db)
	return func(ctx context.Context, from *time.Time, at time.Time) (commonapi.MailCaptureCoverage, error) {
		return registry.MailCoverage(ctx, capture.MailProviders(), from, at)
	}
}
