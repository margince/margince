// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/ai"
)

func routingFixture(t *testing.T, model string) ai.RoutingConfig {
	t.Helper()
	cfg, err := ai.ParseRouting([]byte(`profile: eu_hosted
tiers:
  local_small: {provider: fake, model: ` + model + `}
  cheap_cloud: {provider: fake, model: ` + model + `}
  premium: {provider: fake, model: ` + model + `}
  frontier: {provider: fake, model: ` + model + `}
embeddings: {provider: fake, model: ` + model + `-embed, dimensions: 8}
`))
	if err != nil {
		t.Fatalf("ParseRouting: %v", err)
	}
	return cfg
}

func watcherServing(t *testing.T, cfg ai.RoutingConfig) (*RoutingWatcher, *ai.Router) {
	t.Helper()
	r, err := ai.NewRouter(cfg, nil, ai.DefaultMonthlyTokens, nil, false, nil)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	return &RoutingWatcher{
		target: r, log: slog.New(slog.DiscardHandler),
		seedMarker: func(context.Context) error { return nil },
	}, r
}

// A needless rebind drops every cached completion.
func TestAnUnchangedBindingIsNotRebound(t *testing.T) {
	same := routingFixture(t, "steady")
	w, _ := watcherServing(t, same)
	if w.applyIfChanged(context.Background(), same) {
		t.Error("rebound an unchanged binding; every cached completion would be dropped each tick")
	}
}

func TestAChangedBindingIsAdopted(t *testing.T) {
	w, router := watcherServing(t, routingFixture(t, "before"))
	next := routingFixture(t, "after")

	if !w.applyIfChanged(context.Background(), next) {
		t.Fatal("a changed binding was not adopted")
	}
	if router.RoutingVersion() != next.RoutingVersion() {
		t.Errorf("serving %q, want %q", router.RoutingVersion(), next.RoutingVersion())
	}
	if m, ok := router.CurrentModelForTier(ai.TierPremium); !ok || m.Model != "after" {
		t.Errorf("premium = %+v ok=%v; the rebind did not reach the bound models", m, ok)
	}
}

func TestAVanishedBindingUnbindsTheRunningLanes(t *testing.T) {
	cfg, err := ai.ParseRouting([]byte("profile: eu_hosted\ntiers:\n  premium: {provider: ollama, model: m}\nembeddings: {provider: fake}\n"))
	if err != nil {
		t.Fatal(err)
	}
	w, router := watcherServing(t, cfg)
	if !w.applyIfChanged(context.Background(), ai.RoutingConfig{}) || router.Bound() {
		t.Fatal("the stored binding vanished and the lanes kept serving it")
	}
	fake, fakeRouter := watcherServing(t, routingFixture(t, "dev"))
	if fake.applyIfChanged(context.Background(), ai.RoutingConfig{}) || !fakeRouter.Bound() {
		t.Error("the offline fake was unbound though no stored binding backs it")
	}
}

// A fresh installation may have no model path.
func TestAWatcherWithNothingToRebindIsInert(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	// Pass a pool so the test reaches the path guard.
	pool := &pgxpool.Pool{}
	for name, path := range map[string]*ModelPath{
		"an installation that resolved no path": nil,
		"a path that binds no router":           {},
	} {
		if w := NewRoutingWatcher(pool, path, nil, log); w != nil {
			t.Errorf("%s: got a watcher; there is nothing to keep current", name)
		}
	}
	if w := NewRoutingWatcher(nil, &ModelPath{}, nil, log); w != nil {
		t.Error("a watcher with no pool must be nil; there is nothing to read")
	}
	var nothing *RoutingWatcher
	nothing.Recheck(context.Background())
	nothing.Run(context.Background())
}

func TestTaskOverridesAreAdoptedOnlyWhenTheyChange(t *testing.T) {
	w, router := watcherServing(t, routingFixture(t, "steady"))
	if w.adoptTaskOverrides(context.Background(), ai.TaskOverrides{}) {
		t.Error("republished an empty set over the empty set the Router starts with")
	}

	next := ai.TaskOverrides{ai.TaskCaptureClassify: {Thinking: "low"}}
	if !w.adoptTaskOverrides(context.Background(), next) {
		t.Fatal("a changed set of overrides was not adopted")
	}
	if router.TaskOverridesRevision() != next.Revision() {
		t.Errorf("the Router serves revision %q, want %q", router.TaskOverridesRevision(), next.Revision())
	}
	if w.adoptTaskOverrides(context.Background(), ai.TaskOverrides{ai.TaskCaptureClassify: {Thinking: "low"}}) {
		t.Error("republished an equal set; the revision is over the value, not the map's identity")
	}
}

// A failed marker must survive unchanged ticks until the drift sweep can use it.
func TestAFailedMarkerSeedIsRetriedAndStillAdopts(t *testing.T) {
	w, router := watcherServing(t, routingFixture(t, "before"))
	attempts := 0
	w.seedMarker = func(context.Context) error {
		attempts++
		if attempts < 3 {
			return errors.New("the marker table is unreachable")
		}
		return nil
	}
	next := routingFixture(t, "after")

	if !w.applyIfChanged(context.Background(), next) {
		t.Fatal("a changed binding was not adopted")
	}
	w.markerOwed = true
	for range 3 {
		w.seedTheEmbedMarker(context.Background())
	}
	if attempts != 3 {
		t.Errorf("the marker was attempted %d times, want one per tick until it landed", attempts)
	}
	if w.markerOwed {
		t.Error("the marker landed and the debt is still outstanding")
	}
	// A fourth tick asks for nothing, because nothing is owed.
	w.seedTheEmbedMarker(context.Background())
	if attempts != 3 {
		t.Errorf("a planted marker was seeded again (%d attempts), which is a write per tick forever", attempts)
	}
	if router.RoutingVersion() != next.RoutingVersion() {
		t.Errorf("serving %q after a failed marker seed, want %q",
			router.RoutingVersion(), next.RoutingVersion())
	}
}

func TestMailRoutingRecoversAfterAKeyReadFailsWithoutARotation(t *testing.T) {
	cfg := routingFixture(t, "steady")
	cfg.Profile = ai.ProfileCloudFrontier
	cfg.Tiers = maps.Clone(cfg.Tiers)
	// The review tier and the decision model share a host but not a key, so
	// only the decision model waits on its key.
	cfg.Tiers[ai.TierCheapCloud] = ai.ProviderConfig{Provider: "openai_compatible", Model: "gemini-3.8-flash", BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai"}
	cfg.PremiumDecisions = &ai.DecisionsConfig{Provider: "gemini_decision", Model: "gemini-decision-2"}
	var key string
	cfg = cfg.WithKeys(func(name string) string {
		switch name {
		case "OPENAI_COMPATIBLE_API_KEY":
			return "test"
		case "GEMINI_API_KEY":
			return key
		}
		return ""
	})
	serving := cfg
	serving.PremiumDecisions = nil
	w, router := watcherServing(t, serving)
	if w.applyIfChanged(t.Context(), cfg) || len(router.BoundLadder(ai.TaskMailAssessment)) != 0 {
		t.Fatal("a decision model with no key must not replace the serving clients")
	}
	key = "test"
	if !w.applyIfChanged(t.Context(), cfg) {
		t.Fatal("the watcher did not retry the key read")
	}
	if models := router.BoundLadder(ai.TaskMailAssessment); len(models) != 1 || models[0].Model != "gemini-3.8-flash" {
		t.Fatal("mail is still unavailable after the key recovered")
	}
	if w.applyIfChanged(t.Context(), cfg) {
		t.Fatal("the recovered route should stay bound")
	}
}
