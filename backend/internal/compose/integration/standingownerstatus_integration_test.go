// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// A deal's stored standing belongs to the deal, so its owner's status does not
// decide it. An invited, suspended, deactivated or archived owner's open deal is computed
// with that owner's grants. compose.DealStandingSeat is the seat the standing
// jobs and the Home sentence rewriter are wired with.

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstanding"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

func TestAnOpenDealGetsAStandingWhateverItsOwnersStatus(t *testing.T) {
	t.Parallel()
	e := integration.Setup(t)
	seeded := seedThirtyDeals(t, e)
	deal := seeded.fixture[0].id
	owner := scalar[ids.UUID](t, e, `SELECT owner_id FROM deal WHERE id = $1`, deal)
	e.MoveToRole(t, owner, "rep")
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()), func() time.Time { return seeded.now })
	seats := identity.NewService(e.Pool)
	reading := dealstatus.NewStoredStandings(svc, e.Deals, compose.DealStandingSeat(e.Pool))
	live := dealstatus.NewStoredStandings(svc, e.Deals, dealstanding.OwnerSeat(seats))
	system := principal.SystemActing(e.Admin(), "system:deal-standing")
	recompute := func(label string, stored *dealstatus.StoredStandings) bool {
		t.Helper()
		if err := database.WithTx(system, e.Pool, func(tx pgx.Tx) error {
			_, err := stored.RecomputeTx(system, tx, []ids.UUID{deal})
			return err
		}); err != nil {
			t.Fatalf("%s: recomputing the standing: %+v", label, err)
		}
		return e.WsScalar(t, `SELECT (standing IS NOT NULL)::text FROM deal WHERE id = $1`, deal) == "true"
	}
	if !recompute("active", reading) {
		t.Fatal("an active owner's open deal has no stored standing")
	}
	for _, status := range []struct{ name, set string }{
		{"invited", `UPDATE app_user SET status = 'invited', archived_at = NULL WHERE id = $1`},
		{"suspended", `UPDATE app_user SET status = 'suspended', archived_at = NULL WHERE id = $1`},
		{"deactivated", `UPDATE app_user SET status = 'deactivated', archived_at = NULL WHERE id = $1`},
		{"archived", `UPDATE app_user SET status = 'active', archived_at = now() WHERE id = $1`},
	} {
		e.WsExec(t, status.set, owner)
		// The seat for a member's own acts refuses this owner and clears the standing.
		if recompute(status.name+" live", live) {
			t.Errorf("%s: the live seat still stored a standing, so this case proves nothing", status.name)
		}
		if !recompute(status.name, reading) {
			t.Errorf("%s: the open deal of an %s owner has no stored standing", status.name, status.name)
		}
	}
}
