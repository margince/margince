// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package ai

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestHomeSpendFollowsTheReaderAcrossAttempts(t *testing.T) {
	t.Parallel()
	e := setupRateStore(t)
	ws, ctx := e.seedWorkspace(t.Context(), t)
	rates := e.storeFor(ws)
	router := Router{meter: NewMeter(e.dbFor(ws))}
	reader := func(email string) string {
		var id string
		if err := e.owner.QueryRow(ctx, `INSERT INTO app_user(email,display_name) VALUES ($1,'Seller') RETURNING id::text`, email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	first, second := reader("pat@example.org"), reader("may@example.org")
	route := routeMeta{provider: providerAnthropic, model: "test-home"}
	now := clocktest.Now(t).UTC()
	now = time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC).Add(-time.Minute)
	req := model.Request{MaxTokens: 50000, System: "Review open work."}
	active := WithHomeAccount(ctx, rates, first, false)
	if _, err := router.reserveHome(active, TaskHomeReview, route, req, now); err == nil {
		t.Fatal("unpriced provider admitted")
	}
	e.insertRate(ctx, t, ModelRate{Provider: route.provider, ModelID: route.model, OutputPerMTokMicroUSD: 20_000_000, EffectiveDate: now.AddDate(0, 0, -1)})
	take := func(account context.Context, at time.Time) homeHold {
		h, err := router.reserveHome(account, TaskHomeReview, route, req, at)
		if err != nil || h.amount != 1_000_000 {
			t.Fatalf("reserved %d: %v", h.amount, err)
		}
		return h
	}
	refuse := func(account context.Context, at time.Time) {
		if _, err := router.reserveHome(account, TaskHomeReview, route, req, at); !errors.Is(err, ErrBudgetDeferred) {
			t.Fatalf("wanted budget refusal, got %v", err)
		}
	}
	history := WithHomeAccount(ctx, rates, first, true)
	for _, reason := range []error{providerRefusal(&http.Response{StatusCode: http.StatusTooManyRequests}, "", errors.New("throttled")), ErrProviderUnauthorized, ErrProviderQuota, model.ErrRequestRejected} {
		rejected := take(active, now)
		if err := rejected.settle(ctx, model.Response{}, reason); err != nil {
			t.Fatal(err)
		}
	}
	hold := take(active, now)
	if hold.month != now.Format("2006-01")+"-01" {
		t.Fatal(hold.month)
	}
	if err := hold.settle(ctx, model.Response{InputTokens: 10, OutputTokens: 5000}, nil); err != nil {
		t.Fatal(err)
	}
	partial := take(history, now)
	refuse(history, now)
	if err := partial.settle(ctx, model.Response{InputTokens: 45, OutputTokens: 1}, context.DeadlineExceeded); err != nil {
		t.Fatal(err)
	}
	for _, price := range []int64{0, 50_000} {
		if turns, err := homeTurns(history, now, 3, price); err != nil || turns != 3 {
			t.Fatalf("affordable review at %d: %d %v", price, turns, err)
		}
	}
	if turns, err := homeTurns(history, now, 3, reviewCeilingMicroUSD); err != nil || turns != 1 {
		t.Fatalf("last affordable turn: %d %v", turns, err)
	}
	last := take(active, now)
	refuse(active, now)
	other := WithHomeAccount(ctx, rates, second, true)
	outage := take(other, now)
	if err := outage.settle(ctx, model.Response{}, ErrProviderUnavailable); err != nil {
		t.Fatal(err)
	}
	checkHomeFallback(other, t, now, route, req)
	refuse(other, now)
	late := WithHomeAccount(ctx, rates, reader("lee@example.org"), true)
	for range 2 {
		held := take(late, now)
		if err := held.settle(ctx, model.Response{}, refusedAs(refusalThrottle, errors.New("stream interrupted"))); err != nil {
			t.Fatal(err)
		}
	}
	refuse(late, now)
	next := now.Add(time.Minute)
	take(active, next)
	refuse(active, now)
	if err := last.settle(ctx, model.Response{InputTokens: 1, OutputTokens: 1}, nil); err != nil {
		t.Fatal(err)
	}
	// The two remaining slots must be shared by overlapping workers.
	results := make(chan error, 6)
	for range cap(results) {
		go func() { _, err := router.reserveHome(active, TaskHomeReview, route, req, next); results <- err }()
	}
	admitted := 0
	for range cap(results) {
		if err := <-results; err == nil {
			admitted++
		} else if !errors.Is(err, ErrBudgetDeferred) {
			t.Error(err)
		}
	}
	if admitted != 2 {
		t.Fatalf("admitted %d concurrent calls, want 2", admitted)
	}
	refuse(active, next)
}

func TestHomeRouterStopsBeforeAnUnaffordableDispatch(t *testing.T) {
	t.Parallel()
	e := setupRateStore(t)
	ws, ctx := e.seedWorkspace(t.Context(), t)
	var reader string
	if err := e.owner.QueryRow(ctx, `INSERT INTO app_user(email,display_name) VALUES ('sam@example.org','Sam') RETURNING id::text`).Scan(&reader); err != nil {
		t.Fatal(err)
	}
	now := clocktest.Now(t).UTC()
	route := routeMeta{provider: providerAnthropic, model: "priced-home"}
	e.insertRate(ctx, t, ModelRate{Provider: route.provider, ModelID: route.model, InputPerMTokMicroUSD: 1_000_000, OutputPerMTokMicroUSD: 20_000_000, EffectiveDate: now.AddDate(0, 0, -1)})
	client := fixedResponseClient{resp: model.Response{InputTokens: 50, OutputTokens: 40000, Text: "assessment"}}
	meter := &memMeter{}
	router := assembleRouter(map[Tier]model.Client{TierFrontier: client}, NewFakeClient(), ProfileEUHosted, meter, DefaultMonthlyTokens, nil, map[Tier]routeMeta{TierFrontier: route}, false, nil)
	router.now = func() time.Time { return now }
	req := model.Request{MaxTokens: 50000, System: "Review work"}
	if _, _, err := router.Complete(ctx, TaskHomeReview, req); err == nil {
		t.Fatal("paid call without reader")
	}
	account := WithHomeAccount(ctx, e.storeFor(ws), reader, false)
	for _, prompt := range []string{"one", "two", "three"} {
		req.System = prompt
		if _, _, err := router.Complete(account, TaskHomeReview, req); err != nil {
			t.Fatal(err)
		}
	}
	req.System = "four"
	if _, _, err := router.Complete(account, TaskHomeReview, req); !errors.Is(err, ErrBudgetDeferred) {
		t.Fatalf("fourth call: %v", err)
	}
	if len(meter.records) != 3 {
		t.Fatalf("charged %d attempts", len(meter.records))
	}
	var spent int64
	if err := e.owner.QueryRow(ctx, `SELECT charged_microusd FROM home_review_spend WHERE reader_id=$1`, reader).Scan(&spent); err != nil || spent != 3*800050 {
		t.Fatalf("charged %d: %v", spent, err)
	}
}

func checkHomeFallback(account context.Context, t *testing.T, now time.Time, route routeMeta, req model.Request) {
	t.Helper()
	calls := 0
	traces := &fakeCallStore{}
	router := assembleRouter(map[Tier]model.Client{
		TierFrontier: stubClient{err: context.DeadlineExceeded},
		TierPremium:  countingClient{calls: &calls},
	}, nil, ProfileCloudFrontier, &memMeter{}, DefaultMonthlyTokens, traces,
		map[Tier]routeMeta{TierFrontier: route, TierPremium: route}, false, nil)
	router.now = func() time.Time { return now }
	_, _, err := router.serveCompletion(account, TaskHomeReview, []Tier{TierFrontier, TierPremium}, req)
	if !errors.Is(err, ErrBudgetDeferred) || calls != 0 {
		t.Fatalf("fallback calls %d, error %v", calls, err)
	}
	if len(traces.recorded) != 1 || traces.recorded[0].Tier != TierFrontier || !traces.recorded[0].IsTerminal {
		t.Fatalf("expected only the timed out call, got %v", shapes(traces.recorded))
	}
}
