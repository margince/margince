// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package deals

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// dealClockActor refolds a clock for a write whose caller may not be the system.
const dealClockActor = "system:deal_clock"

// refoldMovedProject refolds the deal's clock when the update moved its
// project. Which meeting counts for a deal reads that project. The refold
// writes the deal row alone, which the update holds. Taking the company here
// would lock it after the deal, against the order every clock writer keeps.
func refoldMovedProject(ctx context.Context, tx pgx.Tx, id ids.DealID, p *storekit.Patch) error {
	if _, moved := p.Moved()[filterProjectID]; !moved {
		return nil
	}
	return RefoldClocksTx(principal.SystemActing(ctx, dealClockActor), tx, []ids.UUID{id.UUID})
}

// RefoldClocksTx moves the last-activity clock of each deal named, outside any
// write to it. It runs when an activity's time comes, or where an older rule
// stored a future clock. The caller holds each deal's row lock. One that names
// several deals takes them through storekit.LockLastActivityTargets.
func RefoldClocksTx(ctx context.Context, tx pgx.Tx, dealIDs []ids.UUID) error {
	if err := auth.RequireSystem(ctx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		SELECT move_last_activity('deal'::regclass, named)
		  FROM unnest(coalesce($1::uuid[], '{}')) named
		 ORDER BY named`, dealIDs); err != nil {
		return fmt.Errorf("deals: refolding last-activity clocks: %w", err)
	}
	return nil
}
