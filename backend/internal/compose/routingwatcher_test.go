// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// What the watcher DECIDES, judged against a real Router and without a
// database. The read it decides on is covered against a real database in
// compose/integration.

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/modules/ai"
)

func routingFixture(t *testing.T, model string) ai.RoutingConfig {
	t.Helper()
	// The fake provider throughout: these tests judge the watcher's decision,
	// and a real vendor would add a credential and a network to a question that
	// has neither.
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

// watcherServing builds a watcher over a REAL Router bound to cfg — not a
// stand-in, so what these tests exercise is the rebind production performs.
func watcherServing(t *testing.T, cfg ai.RoutingConfig) (*RoutingWatcher, *ai.Router) {
	t.Helper()
	r, err := ai.NewRouter(cfg, nil, ai.DefaultMonthlyTokens, nil, false, nil)
	if err != nil {
		t.Fatalf("NewRouter: %v", err)
	}
	// A seeder that plants nothing: these tests judge the rebind decision, and
	// the marker needs a database. The retry test below injects one that
	// fails.
	return &RoutingWatcher{
		target: r, log: slog.New(slog.DiscardHandler),
		seedMarker: func(context.Context) error { return nil },
	}, r
}

// A tick that finds the same binding must do nothing. A rebind drops every
// cached completion, so rebinding unconditionally would empty the cache every
// thirty seconds on an installation nobody has touched.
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

// The stored binding was removed. The role stops calling the provider it named
// and refuses calls, so every surface reads the one state.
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

// A role with nothing to keep current gets a nil watcher, and a nil watcher is
// inert. This is the ORDINARY boot of a fresh installation, not an edge: one
// that has bound no models resolves no path, every role still starts a watcher,
// and ModelPath.Router takes a value receiver — so reaching through the nil
// path dereferences it. That panicked the api on boot until the nil handling
// moved in here, which is why it is asserted rather than assumed.
func TestAWatcherWithNothingToRebindIsInert(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	// A non-nil pool, so the PATH guard is what each case exercises. Passing nil
	// here would return on the pool check and leave the guard under test
	// unreached — the test would pass for the wrong reason, which is how it
	// read before a mutation showed it surviving the guard's removal. The pool
	// is only stored, never dialled, so a zero value is enough.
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

// The overrides ride the same tick as the binding, so the same rule holds: an
// unchanged revision publishes nothing, and a changed one reaches the Router.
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

// A marker that cannot be planted is retried, and the binding serves meanwhile.
//
// The adoption that owes the marker happens once. A failure that cleared the
// debt would leave the drift sweep unable to heal until the next binding
// change or a restart.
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
	// Three ticks: the first two fail and the third lands.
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
	cfg.Providers = map[string]ai.ProviderSettings{"gemini": {}, "gemini_decision": {}}
	var key string
	cfg = cfg.WithKeys(func(name string) string {
		if name == "GEMINI_API_KEY" {
			return key
		}
		return ""
	})
	w, router := watcherServing(t, cfg)
	if len(router.BoundLadder(ai.TaskMailAssessment)) != 0 || w.applyIfChanged(t.Context(), cfg) {
		t.Fatal("a missing key must not churn shared clients")
	}
	key = "test"
	if !w.applyIfChanged(t.Context(), cfg) {
		t.Fatal("the watcher did not retry the key read")
	}
	if models := router.BoundLadder(ai.TaskMailAssessment); len(models) != 1 || models[0].Model != ai.MailReviewModel {
		t.Fatal("mail is still unavailable after the key recovered")
	}
	if w.applyIfChanged(t.Context(), cfg) {
		t.Fatal("the recovered route should stay bound")
	}
}
