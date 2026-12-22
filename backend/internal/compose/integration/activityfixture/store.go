// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

// Package activityfixture binds activity writes without the other feature stores.
package activityfixture

import (
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/capture"
	"github.com/margince/margince/backend/internal/platform/database"
)

// Store uses the same sender identity proof as the activity writer in compose.
func Store(db *database.DB) *activities.Store {
	return activities.NewStore(db).WithIdentityProver(capture.ProvedUnambiguouslyTx)
}
