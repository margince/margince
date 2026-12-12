// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package compose

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/managermove"
)

// DealStatusForHomeReadCost is the deal status service as Home's deal moves
// read it, so the home-read-cost bench times the production wiring. It lives
// behind the integration tag so no shipped binary carries it.
func DealStatusForHomeReadCost(pool *pgxpool.Pool, now func() time.Time) *dealstatus.Service {
	return newDealStatusService(pool, now).
		WithManagerStandings(managermove.Standings(newForecastStore(InstallationDB(pool)), installedRbacObjects()))
}
