// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration_test

// Run one and run two of the Home fixture, each in English, in German and in
// one mixed thread. Every test asserts the whole order of the 30 deals.

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

var homeLangs = []string{"en", "de", "mixed"}

// forEachLanguage runs a test body against a fresh fixture in each language.
func forEachLanguage(t *testing.T, mode smallMode, body func(t *testing.T, h *homeFixture)) {
	t.Helper()
	for _, lang := range homeLangs {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()
			body(t, buildHomeFixture(t, lang, mode))
		})
	}
}

// waitingShapes are the deals with nothing due, in the order their ids give,
// which is how Home breaks a tie between two standings.
var waitingShapes = []string{
	shapeLarge, shapeReviewTask, shapeHeld, shapeProposal, shapeOldClose, shapeOwnMail,
	shapeAway, shapeBounce, shapeDownload, shapeMasked,
}

// order is the list Home shows, as the rules give it, for the small deal in
// the state its run puts it in. Waiting deals follow in id order.
func (h *homeFixture) wantOrder(smallFirst []string, smallAfterActNow []string) []string {
	want := slices.Clone(smallFirst)
	want = append(want, shapeDeadline, shapeTwo, shapeToday)
	want = append(want, smallAfterActNow...)
	want = append(want, shapeReviewB, shapeReviewA, shapeTomorrow, shapeMeeting)
	waiting := append(slices.Clone(waitingShapes), quietShapes...)
	slices.SortFunc(waiting, func(a, b string) int { return bytes.Compare(idBytes(h.deal[a]), idBytes(h.deal[b])) })
	return append(want, waiting...)
}

func idBytes(id ids.UUID) []byte { return id[:] }

func (h *homeFixture) assertOrder(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("order of the 30 deals:\n got %v\nwant %v", got, want)
	}
}

// assertStanding checks the state, the owner and the kind of source of a deal.
func (h *homeFixture) assertStanding(t *testing.T, got map[ids.UUID]dealstatus.Standing, shape string, state dealstatus.State, owner dealstatus.Owner, source dealstatus.SourceKind) dealstatus.Standing {
	t.Helper()
	standing := got[h.deal[shape]]
	if standing.State != state || standing.Owner != owner || standing.Source.Kind != source {
		t.Errorf("%s: %s, owned by %s, citing %s; want %s, %s, %s", shape, standing.State, standing.Owner, standing.Source.Kind, state, owner, source)
	}
	return standing
}

// assertStates checks the state of every deal the run does not look at closer.
func (h *homeFixture) assertStates(t *testing.T, got map[ids.UUID]dealstatus.Standing, small dealstatus.State) {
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
	for shape, state := range want {
		if standing := got[h.deal[shape]]; standing.State != state {
			t.Errorf("%s is %s, want %s", shape, standing.State, state)
		}
	}
}

// dueToday is the buyer's 11:00 of the small deal's request, in the seller's hours.
func (h *homeFixture) dueEleven() time.Time { return monday.Add(11 * time.Hour) }

func TestRunOneTheSmallDealIsFirstAndTheLargeOneWaits(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallMail, func(t *testing.T, h *homeFixture) {
		got, order := h.read()
		h.assertOrder(t, order, h.wantOrder([]string{shapeSmall}, nil))
		h.assertStates(t, got, dealstatus.StateActNow)
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateActNow, dealstatus.OwnerBuyer, dealstatus.SourceRequest)
		if small.Source.ActivityID != h.small.mail || small.DueAt == nil || !small.DueAt.Equal(h.dueEleven()) || !small.DueHasTime {
			t.Errorf("the small deal cites %v due %v (time of day %v), want its buyer's mail %v due %v", small.Source.ActivityID, small.DueAt, small.DueHasTime, h.small.mail, h.dueEleven())
		}
		large := h.assertStanding(t, got, shapeLarge, dealstatus.StateWaiting, dealstatus.OwnerBuyer, dealstatus.SourceExchange)
		for name, standing := range map[string]dealstatus.Standing{"small": small, "large": large} {
			if kind, direction := h.activityKindAndDirection(standing.Source.ActivityID); kind != "email" || direction != "inbound" {
				t.Errorf("the %s deal cites a %s %s, want the buyer's own mail", name, direction, kind)
			}
		}
	})
}

// activityKindAndDirection reads what a cited activity is.
func (h *homeFixture) activityKindAndDirection(id ids.UUID) (kind, direction string) {
	h.t.Helper()
	kind = scalar[string](h.t, h.e, `SELECT kind FROM activity WHERE id = $1`, id)
	direction = scalar[string](h.t, h.e, `SELECT coalesce(direction, '') FROM activity WHERE id = $1`, id)
	return kind, direction
}

func TestRunOneCallMeNextWeekMovesTheSmallDealOutOfActNow(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallNextWeek, func(t *testing.T, h *homeFixture) {
		got, order := h.read()
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateScheduled, dealstatus.OwnerBuyer, dealstatus.SourceRequest)
		x := &standingExpectations{t: t, e: h.e, now: homeNow}
		x.load()
		next, _ := x.due(dueNextWeek)
		if small.DueAt == nil || !small.DueAt.Equal(next) || !small.DueHasTime {
			t.Errorf("the small deal is due %v, want next Monday at the start of the seller's hours %v", small.DueAt, next)
		}
		if order[0] == shapeSmall || slices.Index(order, shapeSmall) < slices.Index(order, shapeToday) {
			t.Errorf("the small deal still sits among the Act now deals: %v", order)
		}
	})
}

func TestRunOneARequestInACallGivesTheSameStandingAsTheMail(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallCall, func(t *testing.T, h *homeFixture) {
		got, order := h.read()
		h.assertOrder(t, order, h.wantOrder([]string{shapeSmall}, nil))
		h.assertStates(t, got, dealstatus.StateActNow)
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateActNow, dealstatus.OwnerBuyer, dealstatus.SourceRequest)
		if small.Source.ActivityID != h.small.call || small.DueAt == nil || !small.DueAt.Equal(h.dueEleven()) || !small.DueHasTime {
			t.Errorf("the small deal cites %v due %v, want its call %v due %v", small.Source.ActivityID, small.DueAt, h.small.call, h.dueEleven())
		}
		if kind, _ := h.activityKindAndDirection(small.Source.ActivityID); kind != "call" {
			t.Errorf("the small deal cites a %s, want the call", kind)
		}
		if small.MoreRequests != 0 {
			t.Errorf("%d more requests, want none: nobody wrote a mail", small.MoreRequests)
		}
	})
}

func TestRunOneAMailAndACallPointingAtOneRequestAreOneRow(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallMailAndCall, func(t *testing.T, h *homeFixture) {
		got, order := h.read()
		h.assertOrder(t, order, h.wantOrder([]string{shapeSmall}, nil))
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateActNow, dealstatus.OwnerBuyer, dealstatus.SourceRequest)
		if small.MoreRequests != 0 {
			t.Errorf("%d more requests, want one request for one thing asked twice", small.MoreRequests)
		}
		if small.Source.ActivityID != h.small.mail {
			t.Errorf("the row cites %v, want the newer of the two, the mail %v", small.Source.ActivityID, h.small.mail)
		}
		if len(small.SameRequest) != 1 || small.SameRequest[0].ActivityID != h.small.call {
			t.Errorf("the row folds %+v, want the call %v", small.SameRequest, h.small.call)
		}
		if reminders := scalar[int](t, h.e, `SELECT count(*) FROM activity WHERE source_system = 'email_request' AND source_activity_id = ANY($1)`, []ids.UUID{h.small.mail, h.small.call}); reminders != 2 {
			t.Errorf("%d reminders stand behind the two sources, want both kept", reminders)
		}
	})
}

func TestRunTwoTheSuggestedSmallDealRanksBetweenActNowAndReview(t *testing.T) {
	t.Parallel()
	forEachLanguage(t, smallReadiness, func(t *testing.T, h *homeFixture) {
		got, order := h.read()
		h.assertOrder(t, order, h.wantOrder(nil, []string{shapeSmall}))
		h.assertStates(t, got, dealstatus.StateSuggested)
		small := h.assertStanding(t, got, shapeSmall, dealstatus.StateSuggested, dealstatus.OwnerMargince, dealstatus.SourceReadiness)
		if len(small.Readiness) != 2 || small.DueAt == nil || !small.DueHasTime || small.DueAt.Before(homeNow) {
			t.Errorf("the suggestion shows %d pieces of evidence and a call time %v (time of day %v), want two and a time of day from now on", len(small.Readiness), small.DueAt, small.DueHasTime)
		}
	})
}
