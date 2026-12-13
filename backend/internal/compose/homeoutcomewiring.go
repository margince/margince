// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/homeoutcome"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/customfields"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeOutcomeHandlers is the HTTP door of the call outcome write inside Server.
type homeOutcomeHandlers struct{ homeoutcome.Handlers }

// newHomeOutcomeHandlers wires the call outcome write to the stores it logs
// through, to the reader of Home's deal row and to the stored standing.
func newHomeOutcomeHandlers(pool *pgxpool.Pool, now func() time.Time) homeOutcomeHandlers {
	db := InstallationDB(pool)
	passes := newDealStandingPasses(pool, slog.Default())
	return homeOutcomeHandlers{homeoutcome.NewHandlers(homeoutcome.New(homeoutcome.Deps{
		Pool:       pool,
		Activities: activities.NewStore(db).WithClock(now).WithRecordZone(installationZoneTx),
		Deals:      deals.NewStore(db, DealsInstallation()),
		Contacts:   newContactsStore(db).WithFieldCatalog(customfields.NewService(pool, nil)),
		Rows:       newHomeDealSource(pool, now),
		Restand: func(ctx context.Context, deal ids.UUID) error {
			_, err := passes.Recompute(principal.SystemActing(ctx, dealStandingActor), []ids.UUID{deal})
			return err
		},
		Now: now,
	}))}
}
