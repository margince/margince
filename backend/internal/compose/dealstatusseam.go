// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/dealadvice"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
)

func newDealStatusService(pool *pgxpool.Pool, now func() time.Time) *dealstatus.Service {
	return dealadvice.Cards(pool, DealsInstallation(), now).WithStandingQueue(queueDealStanding).
		WithHomeRow(newHomeDealSource(pool, now).HomeRow)
}

func newCurrentAdviceService(pool *pgxpool.Pool, now func() time.Time) *dealstatus.Service {
	return dealadvice.Current(pool, DealsInstallation(), now)
}
