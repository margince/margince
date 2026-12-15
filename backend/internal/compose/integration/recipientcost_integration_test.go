// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func TestRecipientDecisionsAddOnlyABoundedIsolatedScan(t *testing.T) {
	t.Parallel()
	e := Setup(t)
	seedOpenTask(t, e)
	for _, home := range []bool{false, true} {
		service, pool, trips := meteredAttention(t, e, clocktest.Now(t).UTC())
		if home {
			service = service.OmittingRelationships().ShapedForHome()
		}
		without := *service
		without.WithRecipientSuggestions(nil)
		read := func(ctx context.Context) error {
			if home {
				_, err := service.WorklistView(ctx, "today", "mine", "all", ids.UUID{}, 100, "")
				return err
			}
			_, err := service.Worklist(ctx, "mine", "all", ids.UUID{}, 0, "")
			return err
		}
		readWithout := func(ctx context.Context) error {
			if home {
				_, err := without.WorklistView(ctx, "today", "mine", "all", ids.UUID{}, 100, "")
				return err
			}
			_, err := without.Worklist(ctx, "mine", "all", ids.UUID{}, 0, "")
			return err
		}
		if err := read(e.Admin()); err != nil {
			t.Fatal(err)
		}
		if err := readWithout(e.Admin()); err != nil {
			t.Fatal(err)
		}
		before := trips.Load()
		_, base := meterRead(e.Admin(), t, pool, readWithout)
		baseTrips := trips.Load() - before
		before = trips.Load()
		_, all := meterRead(e.Admin(), t, pool, read)
		allTrips := trips.Load() - before
		maxTrips := int64(80)
		if home {
			maxTrips = 74
			if base.Statements > 108 {
				t.Errorf("Home without recipient decisions sent %d statements, budget 108", base.Statements)
			}
		}
		if baseTrips > maxTrips {
			t.Errorf("home=%v: other lanes used %d round trips, budget %d", home, baseTrips, maxTrips)
		}
		statements, exchanges, roundTrips := all.Statements-base.Statements, all.Exchanges-base.Exchanges, allTrips-baseTrips
		t.Logf("home=%v: recipient decisions add %d statements, %d exchanges, %d round trips", home, statements, exchanges, roundTrips)
		// The reads above warmed pgx's statement cache, so the scan's SAVEPOINT
		// rides in the exchange of its cached query (deferredcache.go).
		if statements != 3 || exchanges != 1 || roundTrips != 1 {
			t.Errorf("home=%v: the isolated empty-mail scan must add 3 statements in 1 exchange and 1 round trip", home)
		}
	}
}
