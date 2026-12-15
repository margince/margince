// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// The 30-deal fixture of the Home standing, read through GET /home/deals.
// The read must give the states and the order that the fixture's runs specify.
// Run one is the buyer asking by mail. Run two is the buyer showing readiness
// without a request. Both run in English.

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/integration"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/approvals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// homeDeals reads GET /home/deals as the fixture's seller at homeNow, after the
// standing writer has stored every deal's standing as the product's job does.
func (h *homeFixture) homeDeals() crmcontracts.HomeDeals {
	h.t.Helper()
	x := newStoredEnv(h.t, h.e, h.now())
	x.recompute(h.t, slices.Collect(maps.Values(h.deal)))
	svc := compose.NewAttentionService(h.e.Pool, approvals.NewService(h.e.DB()), func() time.Time { return h.now() })
	out, err := svc.HomeDeals(h.maskedReader())
	if err != nil {
		h.t.Fatalf("reading Home's deals: %v", err)
	}
	return out
}

// maskedReader is the seller, who may not see the amount of a deal they cannot change.
func (h *homeFixture) maskedReader() context.Context {
	perms := integration.AccountRepPerms
	perms.Objects = maps.Clone(integration.AccountRepPerms.Objects)
	perms.Objects["signal"] = principal.ObjectGrant{Read: true}
	perms.FieldMasks = []principal.FieldMask{{Object: "deal", Field: "amount_minor", Condition: principal.MaskOutsideWriteAuthority}}
	reader := h.e.As(h.e.Rep1, []ids.UUID{h.e.Team1}, perms)
	if actor, ok := principal.Actor(reader); ok && h.locale != "" {
		actor.Locale = h.locale
		reader = principal.WithActor(reader, actor)
	}
	return reader
}

// rowOrder is the shapes of the rows in the order the read gives them.
func (h *homeFixture) rowOrder(t *testing.T, out crmcontracts.HomeDeals) []string {
	t.Helper()
	order := make([]string, 0, len(out.Deals))
	for i, row := range out.Deals {
		if row.Rank != i {
			t.Errorf("row %d has rank %d", i, row.Rank)
		}
		order = append(order, h.shapeOf(ids.UUID(row.Id)))
	}
	return order
}

// assertHomeOrder checks the rows above Waiting against the fixture's runs.
// The Waiting rows must be the right set. Each one comes before any row due
// later, with undated rows last. Within one due date, newer events come first
// and an undated event comes last. The issue gives no order among deals with
// nothing dated.
func (h *homeFixture) assertHomeOrder(t *testing.T, out crmcontracts.HomeDeals, smallFirst, smallAfterActNow []string) {
	t.Helper()
	got, want := h.rowOrder(t, out), h.wantOrder(smallFirst, smallAfterActNow)
	head := len(want) - len(waitingShapes) - len(quietShapes)
	h.assertOrder(t, got[:head], want[:head])
	if !slices.Equal(slices.Sorted(slices.Values(got[head:])), slices.Sorted(slices.Values(want[head:]))) {
		t.Fatalf("the Waiting rows are %v, want %v", got[head:], want[head:])
	}
	for i := head + 1; i < len(out.Deals); i++ {
		a, b := out.Deals[i-1], out.Deals[i]
		if (a.Due == nil && b.Due != nil) || (a.Due != nil && b.Due != nil && a.Due.At.After(b.Due.At)) {
			t.Errorf("%s comes before %s, which is due sooner", got[i-1], got[i])
		}
		if (a.Due == nil) == (b.Due == nil) && (a.Due == nil || a.Due.At.Equal(b.Due.At)) {
			if a.Source.At != nil && b.Source.At != nil && a.Source.At.Before(*b.Source.At) {
				t.Errorf("%s comes before %s, whose event is newer", got[i-1], got[i])
			}
			if a.Source.At == nil && b.Source.At != nil {
				t.Errorf("%s has no event date and comes before %s, which has one", got[i-1], got[i])
			}
		}
	}
}

func stateOfRow(s dealstatus.State) crmcontracts.HomeDealRowState {
	return crmcontracts.HomeDealRowState(s)
}

// assertRowStates checks the state of every row against the fixture's table.
func (h *homeFixture) assertRowStates(t *testing.T, out crmcontracts.HomeDeals, small dealstatus.State) {
	t.Helper()
	want := map[string]dealstatus.State{
		shapeSmall: small, shapeLarge: dealstatus.StateWaiting, shapeMeeting: dealstatus.StateScheduled,
		shapeReviewTask: dealstatus.StateWaiting, shapeHeld: dealstatus.StateWaiting, shapeProposal: dealstatus.StateWaiting,
		shapeOldClose: dealstatus.StateWaiting, shapeOwnMail: dealstatus.StateWaiting, shapeAway: dealstatus.StateWaiting,
		shapeBounce: dealstatus.StateWaiting, shapeDownload: dealstatus.StateWaiting, shapeMasked: dealstatus.StateWaiting,
		shapeDeadline: dealstatus.StateActNow, shapeTwo: dealstatus.StateActNow, shapeToday: dealstatus.StateActNow,
		shapeTomorrow: dealstatus.StateScheduled, shapeReviewA: dealstatus.StateReview, shapeReviewB: dealstatus.StateReview,
	}
	for _, shape := range quietShapes {
		want[shape] = dealstatus.StateWaiting
	}
	for _, row := range out.Deals {
		shape := h.shapeOf(ids.UUID(row.Id))
		if row.State != stateOfRow(want[shape]) {
			t.Errorf("%s is %s, want %s", shape, row.State, want[shape])
		}
	}
}

func TestHomeDealsGivesTheFixtureRunOneInStateAndOrder(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	out := h.homeDeals()
	if len(out.Deals) != 30 || out.Header.OpenDeals != 30 {
		t.Fatalf("%d rows and %d open deals, want 30 of each", len(out.Deals), out.Header.OpenDeals)
	}
	h.assertHomeOrder(t, out, []string{shapeSmall}, nil)
	h.assertRowStates(t, out, dealstatus.StateActNow)
	if !slices.ContainsFunc(out.Deals, func(r crmcontracts.HomeDealRow) bool {
		return ids.UUID(r.Id) == h.deal[shapeSmall] && r.CountsForToday && r.Action != nil && r.Source.Ref != nil && ids.UUID(r.Source.Ref.Id) == h.small.mail
	}) {
		t.Error("the small deal does not cite its buyer's mail")
	}
}

func TestHomeDealsMasksTheTeammatesAmountAndKeepsTheSmallDealFirst(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallMail)
	out := h.homeDeals()
	if !out.Header.MaskedAmountsLeftOut {
		t.Error("the header does not say a masked amount was left out")
	}
	for _, row := range out.Deals {
		masked := row.AmountMasked != nil && *row.AmountMasked
		if shape := h.shapeOf(ids.UUID(row.Id)); masked != (shape == shapeMasked) {
			t.Errorf("%s: amount masked is %v", shape, masked)
		}
	}
	if order := h.rowOrder(t, out); order[0] != shapeSmall {
		t.Errorf("the small deal is not first: %v", order[:3])
	}
}

func TestHomeDealsGivesTheFixtureRunTwoInStateAndOrder(t *testing.T) {
	t.Parallel()
	h := buildHomeFixture(t, "en", smallReadiness)
	out := h.homeDeals()
	if len(out.Deals) != 30 {
		t.Fatalf("%d rows, want 30", len(out.Deals))
	}
	h.assertHomeOrder(t, out, nil, []string{shapeSmall})
	h.assertRowStates(t, out, dealstatus.StateSuggested)
}
