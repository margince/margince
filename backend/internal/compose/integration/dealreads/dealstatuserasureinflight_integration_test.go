// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package dealreads

import (
	"context"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration/recordfixture"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/dealrooms"
	"github.com/margince/margince/backend/internal/modules/privacy"
	"github.com/margince/margince/backend/internal/modules/search"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A status card is composed from the timeline as it was read and saved a model
// call later. An erasure that commits in between leaves no card behind.
//
// The seat read stands in for the wait: it runs once the timeline is in hand.
func TestACardComposedBeforeAnErasureIsNotStoredAfterIt(t *testing.T) {
	t.Parallel()
	e := recordfixture.Setup(t)
	pipeline, open, _ := recordfixture.DealFixture(t, e)
	now := clocktest.Now(t)
	quotedOn := func(name string) (ids.UUID, ids.DealID) {
		speaker := e.SeedContact(t, name, &e.AdminUser)
		deal := e.SeedDeal(t, name+" rollout", pipeline, open, &e.AdminUser)
		if _, _, err := e.Activities.LogActivity(e.Admin(), activities.LogActivityInput{
			Kind: "note", Subject: new("Retrofit timeline"), Body: new("We need it before March."), Source: "manual",
			Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: speaker}, {EntityType: "deal", EntityID: deal}},
		}); err != nil {
			t.Fatalf("filing %s's note under the deal: %v", name, err)
		}
		return speaker, ids.From[ids.DealKind](deal)
	}
	subject, erasedMidway := quotedOn("Quoted Subject")
	_, undisturbed := quotedOn("Bystander")

	erased := false
	seats := func(_ context.Context, deal ids.DealID, _ time.Time) (dealstatus.Committee, error) {
		if deal != erasedMidway || erased {
			return dealstatus.Committee{}, nil
		}
		erased = true
		return dealstatus.Committee{}, privacy.NewEraser(e.DB()).WithEdgeInvalidator(search.RecomputeEdgesForActivities).
			EraseContact(e.Admin(), subject, "subject request")
	}
	svc := dealstatus.NewService(e.Pool, e.Deals, e.Activities, dealrooms.NewStore(e.DB()),
		func() time.Time { return now }).WithSeats(seats)
	for _, deal := range []ids.DealID{undisturbed, erasedMidway} {
		if _, err := svc.Get(e.Admin(), deal, false); err != nil {
			t.Fatalf("reading the status card: %v", err)
		}
	}

	cards := func(deal ids.DealID) int {
		var n int
		if err := e.Pool.QueryRow(e.Admin(),
			`SELECT count(*) FROM generated_summary WHERE deal_id = $1`, deal).Scan(&n); err != nil {
			t.Fatalf("counting the cached cards: %v", err)
		}
		return n
	}
	if n := cards(undisturbed); n != 1 {
		t.Fatalf("the writer cached %d cards for a deal nothing happened to, want 1: the assertion "+
			"below would pass on a writer that never writes", n)
	}
	if !erased {
		t.Fatal("the erasure never ran, so the card below was not composed across one")
	}
	if n := cards(erasedMidway); n != 0 {
		t.Errorf("%d card(s) composed from the subject's words landed after their erasure", n)
	}
}
