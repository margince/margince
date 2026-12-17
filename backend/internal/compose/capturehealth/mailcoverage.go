// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capturehealth

import (
	"context"
	"time"

	"github.com/margince/margince/backend/internal/compose/mailcoverage"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
)

// Health reads only inspect connections. They need no capture or credential writers.
func Registry(db *database.DB) *capture.Registry {
	return capture.NewRegistry(db, nil, nil, nil)
}

func MailCoverage(db *database.DB) mailcoverage.Reader {
	registry := Registry(db)
	return func(ctx context.Context, from *time.Time, at time.Time) (crmcontracts.MailCaptureCoverage, error) {
		return registry.MailCoverage(ctx, capture.MailProviders(), from, at)
	}
}
