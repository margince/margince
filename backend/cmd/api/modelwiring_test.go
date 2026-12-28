// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// resolveModelPath is the one place the api process runs the declared-
// routing/--ai-fake/neither switch (modelwiring.go); these tests exercise
// all three arms without a database. NewModelPath's construction path
// (ai.NewRouter → ai.NewMeter/compose.NewSeatBudget/ai.NewCallMeter) only
// stores the *pgxpool.Pool in each collaborator — it issues no query
// until a lane actually completes a call — so a nil pool is safe here.
// Proving the fake arm's Router actually TRACES a completed call through
// the real pool needs a live database; that lives in
// internal/compose/integration/ai_fake_modelpath_integration_test.go.

import (
	"bytes"
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// An installation with no binding and no --ai-fake resolves a path over an
// unbound router and reports unconfigured, never a silent default provider.
// The routing watcher binds that same router when an admin saves a model, and
// the state and profile then follow without a restart.
func TestAnUnboundBootAdoptsTheBindingSavedAfterwards(t *testing.T) {
	modelPath, state, profile, err := modelPathFor(context.Background(), ai.RoutingConfig{}, modelPathSpec{}, nil, discardLogger())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if modelPath == nil || modelPath.Router() == nil {
		t.Fatalf("modelPath = %+v, want a path over an unbound router", modelPath)
	}
	if got := state(); got != compose.AIStateUnconfigured {
		t.Fatalf("state = %q, want %q", got, compose.AIStateUnconfigured)
	}
	if profile().State != "unconfigured" || profile().InferenceMode != "none" || len(profile().Providers) != 0 {
		t.Fatalf("profile = %+v, want honest unconfigured posture", profile())
	}
	if got := modelPath.RoutingVersion(); got != "" {
		t.Fatalf("an unbound path reports routing version %q, want empty", got)
	}
	// The watcher is what binds that router later, so a role booted without a
	// binding must get one. The pool is only stored, never dialled.
	if compose.NewRoutingWatcher(&pgxpool.Pool{}, modelPath, nil, discardLogger()) == nil {
		t.Fatal("a role booted without a binding got no routing watcher, so a saved binding would wait for a restart")
	}

	// A wired surface on an unbound path answers the typed ai_not_configured refusal, not a model error.
	_, laneErr := modelPath.Rewrite.Complete(context.Background(), model.Request{})
	if fault, ok := httperr.Classify(laneErr); !ok || fault.Code != httperr.CodeAINotConfigured {
		t.Fatalf("a lane call on an unbound path answered %v, want 409 ai_not_configured", laneErr)
	}

	bound, err := ai.ParseRouting([]byte(`profile: eu_hosted
tiers:
  premium: {provider: ollama, model: saved-large}
embeddings: {provider: fake}
`))
	if err != nil {
		t.Fatalf("ParseRouting: %v", err)
	}
	if err := modelPath.Router().Rebind(bound); err != nil {
		t.Fatalf("Rebind: %v", err)
	}
	if got := state(); got != compose.AIStateConfigured {
		t.Errorf("state after the binding was saved = %q, want %q", got, compose.AIStateConfigured)
	}
	if modelPath.RoutingVersion() == "" {
		t.Error("the lanes still report no routing version after the binding was saved")
	}
	assertProfileModels(t, profile(), map[string]string{"premium": "saved-large"})
}

// TestResolveModelPathFakeArmBindsEveryLane proves --ai-fake resolves a
// real *compose.ModelPath (built over ai.FakeRoutingConfig() through
// compose.NewModelPath, the same constructor the declared-routing arm
// uses) rather than bypassing the Router — every lane must be non-nil,
// or a consumer wired against it would nil-panic on first use.
func TestResolveModelPathFakeArmBindsEveryLane(t *testing.T) {
	modelPath, state, profile, err := modelPathFor(context.Background(), ai.RoutingConfig{}, modelPathSpec{fakeBrain: true}, nil, discardLogger())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if modelPath == nil {
		t.Fatal("modelPath is nil, want a bound path")
	}
	if state() != compose.AIStateFake {
		t.Fatalf("state = %q, want %q", state(), compose.AIStateFake)
	}
	if profile().State != "development" || profile().InferenceMode != "development" || len(profile().Providers) != 0 {
		t.Fatalf("profile = %+v, want development posture without a fake provider label", profile())
	}
	if modelPath.AgentLoop == nil {
		t.Error("AgentLoop lane is nil")
	}
	if modelPath.ColdStart == nil {
		t.Error("ColdStart lane is nil")
	}
	if modelPath.SiteExtract == nil {
		t.Error("SiteExtract lane is nil")
	}
	if modelPath.BriefRanking == nil {
		t.Error("BriefRanking lane is nil")
	}
	if modelPath.DraftReply == nil {
		t.Error("DraftReply lane is nil")
	}
	if modelPath.OfferDraft == nil {
		t.Error("OfferDraft lane is nil")
	}
	if modelPath.Embedder == nil {
		t.Error("Embedder lane is nil")
	}
}

// A stored binding this process cannot BUILD refuses the boot — unless the
// operator asked for the offline fake, which only a dev or test lane does.
//
// The combination is ordinary rather than exotic: a dev stack's bootstrap seeds a
// cloud binding from `seeds.ai_routing`, and the engineer running it may hold no
// key for that vendor. Because a servable stored binding outranks --ai-fake (the
// case above), the flag cannot rescue an unbuildable one either without this —
// which made `make dev` refuse to start over an AI lane nobody was using, while
// the flag on its own command line said what was wanted instead.
//
// Both halves are asserted, because the value is in the asymmetry: production
// never passes --ai-fake and must still fail closed on a binding it cannot serve.
func TestAnUnbuildableBindingFallsBackOnlyWhenTheFakeWasAskedFor(t *testing.T) {
	// Bound to a cloud vendor with no credential resolvable, which is exactly
	// what a keyless dev stack carries after bootstrap.
	cfg, err := ai.ParseRouting([]byte(`profile: cloud_frontier
tiers:
  local_small: {provider: gemini, model: gemini-3.1-flash-lite}
  cheap_cloud: {provider: gemini, model: gemini-3.1-flash-lite}
  premium: {provider: gemini, model: gemini-3.5-flash}
  frontier: {provider: gemini, model: gemini-3.5-flash}
embeddings: {provider: gemini, model: gemini-embedding-001, dimensions: 8}
`))
	if err != nil {
		t.Fatalf("parsing the keyless cloud binding: %v", err)
	}

	// Without the flag: a boot error, and it must name the missing credential
	// rather than starting on something the operator did not choose.
	if _, _, _, err := modelPathFor(
		context.Background(), cfg, modelPathSpec{}, nil, discardLogger()); err == nil {
		t.Fatal("a binding with no resolvable credential booted; a deployment must fail closed on it")
	}

	// With it: the fake serves, and the state SAYS fake so nothing downstream
	// reports canned text as a configured installation.
	path, state, profile, err := modelPathFor(
		context.Background(), cfg, modelPathSpec{fakeBrain: true}, nil, discardLogger())
	if err != nil {
		t.Fatalf("--ai-fake did not rescue an unbuildable binding: %v", err)
	}
	if path == nil {
		t.Fatal("no model path was wired")
	}
	if state() != compose.AIStateFake {
		t.Errorf("state = %q, want %q: a fallback that reports itself as configured hides canned answers", state(), compose.AIStateFake)
	}
	// The same development posture the plain fake arm reports, and no provider
	// label: the profile a reader sees must not name the vendor whose binding
	// could not be built.
	if profile().State != "development" || profile().InferenceMode != "development" || len(profile().Providers) != 0 {
		t.Errorf("profile = %+v, want the development posture without a provider label", profile())
	}
}

// A STORED binding outranks --ai-fake, and nothing else in this package says so.
//
// An installation started with --ai-fake answers from canned text until its
// admin binds a model in Settings -> AI. That binding must win without a
// restart. With the precedence reversed, the flag would pin the installation to
// canned answers. The settings screen would then look broken while obeyed.
func TestBoundRoutingOutranksTheFakeBrain(t *testing.T) {
	cfg := fakeRouting(t)
	_, state, profile, err := modelPathFor(
		context.Background(), cfg, modelPathSpec{fakeBrain: true}, nil, discardLogger())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if state() != compose.AIStateConfigured {
		t.Fatalf("state = %q, want %q: --ai-fake must not displace a stored binding", state(), compose.AIStateConfigured)
	}
	if profile().State != "configured" {
		t.Fatalf("profile().State = %q, want configured", profile().State)
	}
}

// A bound installation resolves the same shape the fake arm does — one Router,
// every lane bound — over an offline (provider: fake) binding, so the case needs
// no external credential and no network access.
func TestResolveModelPathBoundArmBindsEveryLane(t *testing.T) {
	cfg := fakeRouting(t)
	modelPath, state, profile, err := modelPathFor(context.Background(), cfg, modelPathSpec{}, nil, discardLogger())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if modelPath == nil {
		t.Fatal("modelPath is nil, want a bound path")
	}
	if state() != compose.AIStateConfigured {
		t.Fatalf("state = %q, want %q", state(), compose.AIStateConfigured)
	}
	if profile().State != "configured" || profile().InferenceMode != "development" || len(profile().Providers) != 0 {
		t.Fatalf("profile = %+v, want configured fake-file posture without a provider label", profile())
	}
	// Every lane, because that is what the comment claims and what the fake arm
	// checks — a bound installation that wires six of seven is the defect this
	// case exists to catch, and asserting one of them would not see it.
	for name, lane := range map[string]any{
		"AgentLoop":    modelPath.AgentLoop,
		"ColdStart":    modelPath.ColdStart,
		"SiteExtract":  modelPath.SiteExtract,
		"BriefRanking": modelPath.BriefRanking,
		"DraftReply":   modelPath.DraftReply,
		"OfferDraft":   modelPath.OfferDraft,
		"Embedder":     modelPath.Embedder,
	} {
		if lane == nil {
			t.Errorf("%s lane is nil", name)
		}
	}
}

// coldStartSurfaces names every surface coldStartOptions lights up, in the
// order it wires them.
//
// Written out rather than counted, because the count alone is what let this
// list go two surfaces stale: a number that moves says an option was added, and
// says nothing about which — so a failure reads as arithmetic rather than as
// the one question worth asking, which surface just started or stopped
// answering from a model.
var coldStartSurfaces = []string{
	"cold-start", "scrape", "morning brief", "account brief", "company dossier",
	"growth fit", "reply draft", "account draft", "contact draft", "lead draft",
	"next move", "meeting brief", "relationship brief", "task explanation", "room brief", "role proposals",
	"plain-words filter", "intro request", "intro note", "card photo", "reviewed message classification", "reviewed reply classification", "reviewed deal verdict",
	"sales assessment", "report setup", "reader rendering", "polish wording", "chat tasks",
}

// TestColdStartOptionsRespectsResolvedPath proves coldStartOptions is a pure
// consumer of the resolved path now: nil in, nil out (the 501 posture); a bound
// path in, every surface coldStartSurfaces names out.
func TestColdStartOptionsRespectsResolvedPath(t *testing.T) {
	if got := coldStartOptions(nil); got != nil {
		t.Fatalf("coldStartOptions(nil) = %d options, want 0", len(got))
	}
	modelPath, _, _, err := modelPathFor(context.Background(), ai.RoutingConfig{}, modelPathSpec{fakeBrain: true}, nil, discardLogger())
	if err != nil {
		t.Fatalf("resolveModelPath: %v", err)
	}
	if got := coldStartOptions(modelPath); len(got) != len(coldStartSurfaces) {
		t.Fatalf("coldStartOptions(bound path) = %d options, want %d (%s)",
			len(got), len(coldStartSurfaces), strings.Join(coldStartSurfaces, ", "))
	}
}

// TestOfferDraftOptionsRespectsResolvedPath mirrors
// TestColdStartOptionsRespectsResolvedPath for the offer-draft surface.
func TestOfferDraftOptionsRespectsResolvedPath(t *testing.T) {
	if got := offerDraftOptions(nil, nil); got != nil {
		t.Fatalf("offerDraftOptions(nil) = %d options, want 0", len(got))
	}
	modelPath, _, _, err := modelPathFor(context.Background(), ai.RoutingConfig{}, modelPathSpec{fakeBrain: true}, nil, discardLogger())
	if err != nil {
		t.Fatalf("resolveModelPath: %v", err)
	}
	if got := offerDraftOptions(nil, modelPath); len(got) != 1 {
		t.Fatalf("offerDraftOptions(bound path) = %d options, want 1 (offer draft)", len(got))
	}
}

// TestVatCheckEnqueueOptionsRespectsConfiguredBaseURL pins that the api role
// must not queue a consultation no worker in the installation will ever
// service: an unconfigured installation binds no enqueue at all, so
// contacts.ErrNoVatRegisterConfigured is what a request meets instead.
func TestVatCheckEnqueueOptionsRespectsConfiguredBaseURL(t *testing.T) {
	if got := vatCheckEnqueueOptions(nil, ""); got != nil {
		t.Fatalf("vatCheckEnqueueOptions(unconfigured) = %d options, want 0", len(got))
	}
	if got := vatCheckEnqueueOptions(nil, "https://ec.europa.eu/taxation_customs/vies"); len(got) != 1 {
		t.Fatalf("vatCheckEnqueueOptions(configured) = %d options, want 1 (vat-check enqueue)", len(got))
	}
}

// TestJobEnqueueOptionsGatesVatCheckOnConfiguredBaseURL exercises the actual
// call site rather than the helper alone, so a regression that stops passing
// vatCheckBaseURL through — or that has vatCheckEnqueueOptions fire the same
// way regardless of it — shows up here even if that helper's own test above
// still passes in isolation. A nil pool is safe — jobs.NewInserter builds an
// insert-only River client without touching the database until Enqueue is
// called.
func TestJobEnqueueOptionsGatesVatCheckOnConfiguredBaseURL(t *testing.T) {
	unconfigured, err := jobEnqueueOptions(nil, discardLogger(), nil, queueGates{})
	if err != nil {
		t.Fatalf("jobEnqueueOptions(unconfigured): %v", err)
	}
	configured, err := jobEnqueueOptions(nil, discardLogger(), nil,
		queueGates{vatCheck: "https://ec.europa.eu/taxation_customs/vies"})
	if err != nil {
		t.Fatalf("jobEnqueueOptions(configured): %v", err)
	}
	if len(configured) != len(unconfigured)+1 {
		t.Fatalf("configured yielded %d options, unconfigured %d — want exactly one more (the VAT-check enqueue)",
			len(configured), len(unconfigured))
	}
}

// The geocode half of the same rule, and the case that would have caught this:
// the api used to wire the coordinate-lookup enqueue unconditionally, so an
// installation that set MARGINCE_GEOCODE_BASE_URL on the worker alone queued a
// lookup for every address write and the worker answered each with
// contacts.GeocodeFailed — a confident wrong answer about why geocoding does not
// work.
func TestGeocodeEnqueueOptionsRespectsConfiguredBaseURL(t *testing.T) {
	if got := geocodeEnqueueOptions(nil, "off"); got != nil {
		t.Fatalf("geocodeEnqueueOptions(off) = %d options, want 0", len(got))
	}
	for _, setting := range []string{"", "  ", "public", "https://nominatim.internal"} {
		if got := geocodeEnqueueOptions(nil, setting); len(got) != 1 {
			t.Fatalf("geocodeEnqueueOptions(%q) = %d options, want 1 (geocode enqueue)", setting, len(got))
		}
	}
}

// The call site, for the reason the VAT one above gives: a regression that
// stops passing the base URL through would leave that helper's own test green.
func TestJobEnqueueOptionsGatesGeocodingOnConfiguredBaseURL(t *testing.T) {
	unconfigured, err := jobEnqueueOptions(nil, discardLogger(), nil, queueGates{geocode: "off"})
	if err != nil {
		t.Fatalf("jobEnqueueOptions(unconfigured): %v", err)
	}
	configured, err := jobEnqueueOptions(nil, discardLogger(), nil, queueGates{})
	if err != nil {
		t.Fatalf("jobEnqueueOptions(configured): %v", err)
	}
	if len(configured) != len(unconfigured)+1 {
		t.Fatalf("configured yielded %d options, unconfigured %d — want exactly one more (the geocode enqueue)",
			len(configured), len(unconfigured))
	}
}

// A gate that goes quiet has to SAY so at boot.
//
// The failure this warns about is an installation that set the variable on the
// worker alone, following what the docs said before these roles both read it.
// Without a line naming the variable, the only symptom is a rep asking weeks
// later why a number is never verified or why a company has no coordinates —
// in a different surface, with nothing to search for.
func TestAnUnconfiguredGateAnnouncesItselfAtBoot(t *testing.T) {
	for _, tc := range []struct {
		name  string
		gates queueGates
		wants []string
		quiet []string
	}{
		{
			name:  "VAT unset, geocoding off",
			gates: queueGates{geocode: "off"},
			wants: []string{"MARGINCE_VAT_CHECK_BASE_URL", "MARGINCE_GEOCODE_BASE_URL"},
		},
		{
			name:  "geocoding unset (on), VAT not",
			gates: queueGates{},
			wants: []string{"MARGINCE_VAT_CHECK_BASE_URL"},
			quiet: []string{"MARGINCE_GEOCODE_BASE_URL"},
		},
		{
			name:  "both configured",
			gates: queueGates{vatCheck: "public", geocode: "public"},
			quiet: []string{"MARGINCE_VAT_CHECK_BASE_URL", "MARGINCE_GEOCODE_BASE_URL"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var said bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&said, nil))
			if _, err := jobEnqueueOptions(nil, logger, nil, tc.gates); err != nil {
				t.Fatalf("jobEnqueueOptions: %v", err)
			}
			for _, want := range tc.wants {
				if !strings.Contains(said.String(), want) {
					t.Errorf("boot said nothing about %s going quiet:\n%s", want, said.String())
				}
			}
			for _, quiet := range tc.quiet {
				if strings.Contains(said.String(), quiet) {
					t.Errorf("boot warned about %s while it was configured:\n%s", quiet, said.String())
				}
			}
		})
	}
}

// The two gates are independent, which is what keeps queueGates from being one
// switch wearing two names: an installation that consults a VAT register and
// geocodes nothing must get the consultation enqueue and not the lookup one.
func TestTheTwoQueueGatesAnswerSeparately(t *testing.T) {
	neither, err := jobEnqueueOptions(nil, discardLogger(), nil, queueGates{geocode: "off"})
	if err != nil {
		t.Fatalf("jobEnqueueOptions(neither): %v", err)
	}
	both, err := jobEnqueueOptions(nil, discardLogger(), nil,
		queueGates{vatCheck: "https://ec.europa.eu/taxation_customs/vies", geocode: "public"})
	if err != nil {
		t.Fatalf("jobEnqueueOptions(both): %v", err)
	}
	if len(both) != len(neither)+2 {
		t.Fatalf("both configured yielded %d options, neither %d — want exactly two more, one per gate",
			len(both), len(neither))
	}
}

// fakeRouting parses a fully offline binding (every tier + embeddings on the
// fake provider) so the bound arm can be exercised with no credential and no
// network. Parsed from bytes rather than written to a file and read back: the
// routing file is retired, and the shape is what these cases are about.
func fakeRouting(t *testing.T) ai.RoutingConfig {
	t.Helper()
	const routing = `profile: eu_hosted
tiers:
  local_small: { provider: fake }
  cheap_cloud: { provider: fake }
  premium: { provider: fake }
embeddings:
  provider: fake
`
	cfg, err := ai.ParseRouting([]byte(routing))
	if err != nil {
		t.Fatalf("parsing the offline binding: %v", err)
	}
	return cfg
}

// An Option hides the lane it binds, so the wiring source is read instead. The
// rewrite endpoint rides its own premium-first lane, never the drafting one.
func TestTheRewriteEndpointRidesTheRewriteLane(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "modelwiring.go", nil, 0)
	if err != nil {
		t.Fatalf("parsing modelwiring.go: %v", err)
	}
	var lanes []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		if fn, ok := call.Fun.(*ast.SelectorExpr); ok && fn.Sel.Name == "WithRewrite" {
			if lane, ok := call.Args[0].(*ast.SelectorExpr); ok {
				lanes = append(lanes, lane.Sel.Name)
			}
		}
		return true
	})
	if len(lanes) != 1 || lanes[0] != "Rewrite" {
		t.Errorf("compose.WithRewrite is bound to the lanes %v, want exactly modelPath.Rewrite", lanes)
	}
	if lead := ai.TaskLadder(ai.TaskRewrite)[0]; lead != ai.TierPremium {
		t.Errorf("the rewrite ladder leads with %q, want premium", lead)
	}
}

// Settings, AI models, saves a binding the routing watcher adopts within a minute.
func TestABoundPathFollowsARebindWithoutARestart(t *testing.T) {
	const bound = `profile: eu_hosted
tiers:
  local_small: {provider: ollama, model: first-small}
  premium: {provider: ollama, model: first-large}
embeddings: {provider: fake}
`
	parse := func(doc string) ai.RoutingConfig {
		cfg, err := ai.ParseRouting([]byte(doc))
		if err != nil {
			t.Fatalf("ParseRouting: %v", err)
		}
		return cfg
	}
	modelPath, state, profile, err := modelPathFor(context.Background(), parse(bound), modelPathSpec{}, nil, discardLogger())
	if err != nil || state() != compose.AIStateConfigured {
		t.Fatalf("modelPathFor = state %q err %v, want a configured path", state(), err)
	}
	bootVersion := modelPath.RoutingVersion()
	if err := modelPath.Router().Rebind(parse(strings.ReplaceAll(bound, "first-", "second-"))); err != nil {
		t.Fatalf("Rebind: %v", err)
	}
	if modelPath.RoutingVersion() == bootVersion {
		t.Error("the routing version the briefs fingerprint against kept its boot value")
	}
	assertProfileModels(t, profile(), map[string]string{"local_small": "second-small", "premium": "second-large"})
}

// A boot that fell back to the fake starts the same watcher, so an admin who
// then binds a servable model sees it named.
func TestAFakeBootProfileFollowsTheBindingTheWatcherAdopts(t *testing.T) {
	modelPath, state, profile, err := modelPathFor(context.Background(), ai.RoutingConfig{}, modelPathSpec{fakeBrain: true}, nil, discardLogger())
	if err != nil || state() != compose.AIStateFake {
		t.Fatalf("modelPathFor = state %q err %v, want the fake path", state(), err)
	}
	if got := profile().State; got != "development" {
		t.Fatalf("fake boot profile state = %q, want development", got)
	}
	bound, err := ai.ParseRouting([]byte(`profile: eu_hosted
tiers:
  premium: {provider: ollama, model: bound-large}
embeddings: {provider: fake}
`))
	if err != nil {
		t.Fatalf("ParseRouting: %v", err)
	}
	if err := modelPath.Router().Rebind(bound); err != nil {
		t.Fatalf("Rebind: %v", err)
	}
	if got := profile().State; got != "configured" {
		t.Errorf("profile state after the watcher adopted a binding = %q, want configured", got)
	}
	assertProfileModels(t, profile(), map[string]string{"premium": "bound-large"})
}

// assertProfileModels holds the profile to these tier models and no others, so an
// empty list or a stale one beside the new one fails.
func assertProfileModels(t *testing.T, profile ai.PublicProfile, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	for _, m := range profile.ConfiguredModels {
		got[string(m.Tier)] = m.Model
	}
	if !maps.Equal(got, want) {
		t.Errorf("profile models = %v, want %v", got, want)
	}
}

// Removing the stored binding unbinds the router, and the state and profile every
// surface reads follow it.
func TestARemovedBindingReadsUnconfiguredEverywhere(t *testing.T) {
	cfg, err := ai.ParseRouting([]byte("profile: eu_hosted\ntiers:\n  premium: {provider: ollama, model: m}\nembeddings: {provider: fake}\n"))
	if err != nil {
		t.Fatalf("ParseRouting: %v", err)
	}
	modelPath, state, profile, err := modelPathFor(context.Background(), cfg, modelPathSpec{}, nil, discardLogger())
	if err != nil || state() != compose.AIStateConfigured {
		t.Fatalf("modelPathFor = state %q err %v, want a configured path", state(), err)
	}
	modelPath.Router().Unbind()
	if got := state(); got != compose.AIStateUnconfigured {
		t.Errorf("state after the binding was removed = %q, want unconfigured", got)
	}
	if got := profile().State; got != "unconfigured" {
		t.Errorf("profile after the binding was removed = %q, want unconfigured", got)
	}
	if _, laneErr := modelPath.Rewrite.Complete(context.Background(), model.Request{}); !errors.Is(laneErr, httperr.ErrNotConfigured) {
		t.Errorf("a lane call after removal answered %v, want the not-configured refusal", laneErr)
	}
}
