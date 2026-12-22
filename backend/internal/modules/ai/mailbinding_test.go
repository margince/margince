// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func mailRoutingFixture(t *testing.T) RoutingConfig {
	t.Helper()
	cfg := FakeRoutingConfig()
	cfg.Profile = ProfileCloudFrontier
	cfg.Tiers[TierCheapCloud] = ProviderConfig{Provider: providerGemini, Model: gemini38Flash}
	cfg.Tiers[TierPremium] = ProviderConfig{Provider: ProviderFake, Model: "shared"}
	cfg.Decisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionModel}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionTwo}
	stored, err := FromStored(cfg, cloudKeyFor(providerGemini, "test"))
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

// Replace HTTP only after the production router has built both adapters.
func captureMailHTTP(t *testing.T, r *Router, transport roundTripFunc) {
	t.Helper()
	b := r.bindingFor(TaskMailAssessment)
	if b.decisions == nil {
		t.Fatalf("no mail decisions: %v", b.mailErr)
	}
	d, ok := b.decisions.client.(*decisionClient)
	if !ok {
		t.Fatal("missing decisions adapter")
	}
	review, ok := b.clients[TierCheapCloud].(*trackedClient)
	if !ok {
		t.Fatal("missing provider health check")
	}
	g, ok := review.Client.(*geminiClient)
	if !ok {
		t.Fatal("missing review adapter")
	}
	d.http = &http.Client{Transport: transport}
	g.http = &http.Client{Transport: transport}
}

func TestMailUsesItsOwnPairAndPaysOncePerAnswer(t *testing.T) {
	cfg := mailRoutingFixture(t)
	f := newDecideFixture(t, nil, 0)
	if err := f.router.Rebind(cfg); err != nil {
		t.Fatal(err)
	}
	check := &restrictedOnly{}
	f.router.WithSubjectRestrictions(check)
	ordinary := f.router.BoundModels()
	want := []ModelRef{{Provider: providerGemini, Model: gemini38Flash}}
	if !reflect.DeepEqual(f.router.BoundLadder(TaskMailAssessment), want) ||
		ordinary[TierPremium].Model != "shared" || ordinary[TierDecideLane].Model != geminiDecisionModel ||
		ordinary[TierCheapCloud].Model != gemini38Flash {
		t.Fatalf("wrong shared or private bindings: %v", ordinary)
	}
	decisionBody := string(fixture(t, "decision_gemini_response.json"))
	var decisions, reviews int
	captureMailHTTP(t, f.router, func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("x-goog-api-key") != "test" {
			t.Error("wrong credential")
		}
		var body string
		switch req.URL.String() {
		case defaultGeminiDecisionEndpoint:
			decisions++
			var q struct{ Model string }
			if err := json.NewDecoder(req.Body).Decode(&q); err != nil || q.Model != geminiDecisionTwo {
				t.Errorf("decision model %q: %v", q.Model, err)
			}
			body = decisionBody
		case defaultGeminiBaseURL + "/models/" + gemini38Flash + ":generateContent":
			reviews++
			body = `{"modelVersion":"` + gemini38Flash + `","candidates":[{"content":{"role":"model","parts":[{"text":"answer"}]},"finishReason":"STOP"}],
				"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10}}`
		default:
			t.Fatalf("unexpected model route: %s", req.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	q := triageQuestion
	q.Model = geminiDecisionTwo
	subjects := &model.Subjects{Activities: []ids.UUID{ids.NewV7()}}
	ctx := wsContext(t)
	answer, err := f.router.DecideMail(ctx, TaskMailAssessment, "classification", q, subjects)
	if err != nil || answer.Answers["kind"].Choice != "company" {
		t.Fatalf("decision refused: %v", err)
	}
	req := triageLLMRequest
	req.Subjects, req.Model = subjects, gemini38Flash
	review, _, err := f.router.Complete(ctx, TaskMailAssessment, req)
	if err != nil || review.Text != "answer" {
		t.Fatalf("review refused: %v", err)
	}
	if decisions != 1 || reviews != 1 || check.asked != 2 || !reflect.DeepEqual(ordinary, f.router.BoundModels()) {
		t.Fatalf("decisions %d, reviews %d, access checks %d or shared routes changed", decisions, reviews, check.asked)
	}
	assertMailCharges(t, f)
}

func assertMailCharges(t *testing.T, f decideFixture) {
	t.Helper()
	if len(f.store.recorded) != 2 || len(f.meter.records) != 2 {
		t.Fatalf("attempts %d, charges %d", len(f.store.recorded), len(f.meter.records))
	}
	if len(f.store.configSnapshots) != 2 {
		t.Fatal("missing billing snapshots")
	}
	for _, snapshot := range f.store.configSnapshots {
		if snapshot.RoutingConfigHash == f.router.RoutingVersion() || snapshot.RoutingConfigHash == "" {
			t.Fatal("mail attempts were attributed to the shared routes")
		}
	}
	rates := SeedModelRates(time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	for i, want := range []struct {
		tier              Tier
		provider, modelID string
		in, out           int
	}{
		{TierDecidePremiumLane, providerGeminiDecision, geminiDecisionTwo, 163, 0},
		{TierCheapCloud, providerGemini, gemini38Flash, 100, 10},
	} {
		call := f.store.recorded[i]
		usage := f.meter.records[i]
		if call.Task != TaskMailAssessment || call.Tier != want.tier || call.Provider != want.provider || call.ModelID != want.modelID ||
			call.ServedModel != want.modelID || call.TokensIn != want.in || call.TokensOut != want.out ||
			usage.Task != call.Task || usage.Tier != call.Tier || usage.TokensIn != want.in || usage.TokensOut != want.out {
			t.Errorf("incorrect usage for %s, got %q/%q, %d/%d", want.tier, call.Provider, call.ModelID, usage.TokensIn, usage.TokensOut)
		}
		if !slices.ContainsFunc(rates, func(rate ModelRate) bool {
			return rate.Provider == call.Provider && rate.ModelID == call.ModelID && PriceCall(usage, rate) > 0
		}) {
			t.Errorf("no charge for %s", want.modelID)
		}
	}
}

func TestMailReviewKeepsOnlyAnAnswerTheBoundModelWrote(t *testing.T) {
	f := newDecideFixture(t, nil, 0)
	if err := f.router.Rebind(mailRoutingFixture(t)); err != nil {
		t.Fatal(err)
	}
	var served string
	captureMailHTTP(t, f.router, func(*http.Request) (*http.Response, error) {
		body := `{"modelVersion":"` + served + `","candidates":[{"content":{"role":"model","parts":[{"text":"answer"}]},"finishReason":"STOP"}],
			"usageMetadata":{"promptTokenCount":100,"candidatesTokenCount":10}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	req := triageLLMRequest
	req.Subjects = &model.Subjects{Activities: []ids.UUID{ids.NewV7()}}
	for _, tc := range []struct {
		served string
		kept   bool
	}{
		{gemini38Flash, true},
		{gemini38Flash + "-20261101", true},
		{"gemini-other", false},
	} {
		served = tc.served
		_, _, err := f.router.Complete(wsContext(t), TaskMailAssessment, req)
		if kept := err == nil; kept != tc.kept || !tc.kept && !errors.Is(err, errMailReviewSwitched) {
			t.Errorf("served %q: err = %v, want kept %v", tc.served, err, tc.kept)
		}
	}
	req.Model = "gemini-other"
	if _, _, err := f.router.Complete(wsContext(t), TaskMailAssessment, req); !errors.Is(err, ErrMailNotAttempted) {
		t.Fatalf("a request naming another review model was sent: %v", err)
	}
}

func TestMailRefusesPaymentWhenReviewIsUnavailable(t *testing.T) {
	cfg := mailRoutingFixture(t)
	f := newDecideFixture(t, nil, 0)
	if err := f.router.Rebind(cfg); err != nil {
		t.Fatal(err)
	}
	captureMailHTTP(t, f.router, func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected paid call")
		return nil, errors.New("unexpected paid call")
	})
	q := triageQuestion
	q.Model = geminiDecisionTwo
	req := triageLLMRequest
	req.Subjects = &model.Subjects{Activities: []ids.UUID{ids.NewV7()}}
	ask := func() error {
		_, err := f.router.DecideMail(wsContext(t), TaskMailAssessment, "classification", q, req.Subjects)
		return err
	}
	req.Model = "different"
	if _, _, err := f.router.Complete(wsContext(t), TaskMailAssessment, req); !errors.Is(err, ErrMailNotAttempted) {
		t.Fatal("allowed another model")
	}
	req.Model = gemini38Flash
	for _, spent := range []int64{90, 100} {
		f.meter.spent = spent
		if err := ask(); !errors.Is(err, ErrMailNotAttempted) || !errors.Is(err, ErrBudgetDeferred) {
			t.Fatalf("spent %d: decision %v", spent, err)
		}
		if _, _, err := f.router.Complete(wsContext(t), TaskMailAssessment, req); !errors.Is(err, ErrBudgetDeferred) {
			t.Fatalf("spent %d: review %v", spent, err)
		}
	}
	f.meter.spent = 0
	if err := f.router.Rebind(FakeRoutingConfig()); err != nil {
		t.Fatal(err)
	}
	if err := ask(); !errors.Is(err, ErrMailNotAttempted) {
		t.Fatalf("removed provider still available: %v", err)
	}
	if len(f.meter.records) != 0 || len(f.store.recorded) != 0 {
		t.Fatal("billed an attempt without a usable mail route")
	}
}

func TestMailRecoversFromABlockedReviewProvider(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Profile = ProfileCloudFrontier
	cfg.Tiers[TierCheapCloud] = ProviderConfig{Provider: providerGemini, Model: gemini38Flash}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionTwo}
	cfg = cfg.WithKeys(cloudKeyFor(providerGemini, "test"))
	r, err := NewLocalRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Unbind)
	if r.ServesOnlyFake() || r.binding().decisions != nil {
		t.Fatal("the Premium decision model changed the Default one or escaped the provider census")
	}
	health := Handlers{}.WithTaskRouter(r)
	if got := health.configuredProviders(); !slices.Contains(got, providerGemini) || !slices.Contains(got, providerGeminiDecision) {
		t.Fatal("health omitted the mail providers")
	}
	status := sharedProviderHealth.tracker(providerGemini)
	status.observe(admission{}, ErrProviderUnauthorized)
	q := triageQuestion
	q.Model = geminiDecisionTwo
	captureMailHTTP(t, r, func(*http.Request) (*http.Response, error) {
		t.Fatal("spent on a decision with the reviewer blocked")
		return nil, errors.New("unexpected paid call")
	})
	_, err = r.DecideMail(wsContext(t), TaskMailAssessment, "classification", q, &model.Subjects{Activities: []ids.UUID{ids.NewV7()}})
	if !errors.Is(err, ErrMailNotAttempted) || !errors.Is(err, ErrProviderDown) {
		t.Fatalf("expected a refusal before dispatch, got %v", err)
	}
	if err := r.Rebind(cfg.WithKeys(cloudKeyFor(providerGemini, "rotated"))); err != nil {
		t.Fatal(err)
	}
	if status.current().Health != model.HealthOK {
		t.Fatal("rebind retained the old provider block")
	}
	status.observe(admission{}, ErrProviderUnauthorized)
	r.Unbind()
	if status.current().Health != model.HealthOK || r.Bound() || len(health.configuredProviders()) != 0 {
		t.Fatal("unbinding retained the mail provider")
	}
}

func TestMailReviewsOnItsTaskTierAndShowsItsPair(t *testing.T) {
	cfg := mailRoutingFixture(t)
	router, err := NewLocalRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	profile := router.ConfiguredProfile()
	if !slices.Contains(profile.Providers, "gemini") || profile.InferenceMode != "cloud" {
		t.Fatal("the provider list must disclose the mail route")
	}
	defaults := cfg
	defaults.Providers = map[string]ProviderSettings{
		providerGemini:         {BaseURL: defaultGeminiBaseURL},
		providerGeminiDecision: {BaseURL: defaultGeminiDecisionEndpoint},
	}
	if router.MailRoutingChanged(defaults) {
		t.Fatal("writing the same defaults would recreate the clients")
	}
	var seen bool
	for _, row := range FeatureRoutes(cfg, cfg, BandNormal) {
		if Task(row.Task) != TaskMailAssessment {
			continue
		}
		seen = true
		if !row.DecisionFirst || row.DecisionCandidate == nil || row.DecisionCandidate.Model != geminiDecisionTwo ||
			len(row.EffectiveCandidates) != 1 || row.EffectiveCandidates[0].Model != gemini38Flash || row.LeadingTier != string(TierCheapCloud) {
			t.Error("preview did not show the decision model and the review tier")
		}
	}
	if !seen {
		t.Fatal("missing mail preview")
	}
	moved := cfg
	moved.Providers = map[string]ProviderSettings{
		providerGemini:         {BaseURL: "https://example.org/models"},
		providerGeminiDecision: {BaseURL: "https://example.org/decisions"},
	}
	gateway, err := FromStored(StoredShape(moved), cfg.keys)
	if err != nil {
		t.Fatal(err)
	}
	if !router.MailRoutingChanged(gateway) {
		t.Fatal("the worker would keep the old mail hosts")
	}
	plan := gateway.mailPlan()
	if plan.Decisions == nil || plan.Decisions.BaseURL != moved.Providers[providerGeminiDecision].BaseURL ||
		plan.Tiers[TierCheapCloud].BaseURL != moved.Providers[providerGemini].BaseURL {
		t.Fatal("did not bind both provider hosts")
	}
}

// Mail reviews on frontier when it shares the decision model's host. Otherwise
// it reviews on the next ladder tier at that host.
func TestMailReviewsOnFrontierFirst(t *testing.T) {
	for name, tc := range map[string]struct {
		frontier ProviderConfig
		want     Tier
	}{
		"frontier at the decision host": {ProviderConfig{Provider: providerGemini, Model: GeminiMailReviewModel}, TierFrontier},
		"frontier at another host":      {ProviderConfig{Provider: ProviderFake, Model: "shared"}, TierCheapCloud},
	} {
		cfg := mailRoutingFixture(t)
		cfg.Tiers[TierFrontier] = tc.frontier
		plan, err := cfg.mailPlanOrReason()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := plan.Ladder(TaskMailAssessment); !slices.Equal(got, []Tier{tc.want}) || plan.Tiers[tc.want].Model != cfg.Tiers[tc.want].Model {
			t.Errorf("%s: mail reviews on %v, want %s", name, got, tc.want)
		}
	}
}

// Named providers alone do not bind mail. It reviews on a tier of its own
// ladder, and with none at the decision model's host it stays off.
func TestNamedProvidersWithoutAMailTierDoNotBindMail(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Profile = ProfileCloudFrontier
	cfg.Providers = map[string]ProviderSettings{providerGemini: {}, providerGeminiDecision: {}}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionTwo}
	stored, err := FromStored(cfg, cloudKeyFor(providerGemini, "test"))
	if err != nil {
		t.Fatal(err)
	}
	if err := stored.MailBindingProblem(); err == nil || stored.mailPlan().Decisions != nil {
		t.Fatal("mail bound with no tier on its decision host")
	}
}

func TestMailRequiresBothProviderChoicesAndTheReviewBudget(t *testing.T) {
	cfg := mailRoutingFixture(t)
	for name, change := range map[string]func(*RoutingConfig){
		"no key": func(c *RoutingConfig) { *c = c.WithKeys(noCloudKeys()) },
		"no tier on the decision host": func(c *RoutingConfig) {
			c.Tiers = maps.Clone(c.Tiers)
			c.Tiers[TierCheapCloud] = ProviderConfig{Provider: ProviderFake, Model: "shared"}
		},
		"no Premium decision model": func(c *RoutingConfig) { c.PremiumDecisions = nil },
		"Default tier with none bound": func(c *RoutingConfig) {
			c.Decisions, c.TaskDecisions = nil, map[Task]DecisionTier{TaskMailAssessment: DecisionTierDefault}
		},
		"sovereign":  func(c *RoutingConfig) { c.Profile = ProfileSovereign },
		"EU hosting": func(c *RoutingConfig) { c.Profile = ProfileEUHosted },
		"only the decision gateway": func(c *RoutingConfig) {
			c.Providers = map[string]ProviderSettings{providerGeminiDecision: {BaseURL: "https://example.org/decisions"}}
		},
	} {
		c := cfg
		change(&c)
		if pair, err := c.mailPlan().bindMail(c.keys); pair != nil || err == nil {
			t.Errorf("%s unexpectedly enabled mail calls", name)
		}
	}
	for _, band := range []string{BandDegraded, BandQueued} {
		for _, row := range FeatureRoutes(cfg, cfg, band) {
			if Task(row.Task) == TaskMailAssessment && (row.DecisionFirst || len(row.EffectiveCandidates) != 0 || row.Impact != "budget_blocked") {
				t.Errorf("%s would spend on mail", band)
			}
		}
	}
}

func TestGeminiEmbeddingAndSharedDecisionsDoNotSelectMail(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Profile = ProfileCloudFrontier
	cfg.Embeddings.ProviderConfig = ProviderConfig{Provider: providerGemini, Model: "embedding"}
	cfg.Decisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionModel}
	stored, err := FromStored(StoredShape(cfg), cloudKeyFor(providerGemini, "test"))
	if err != nil {
		t.Fatal(err)
	}
	if stored.mailPlan().Decisions != nil {
		t.Fatal("selected mail from unrelated provider choices")
	}
}

func TestHealthIncludesEmbeddingProviderWithoutAnExplicitModel(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Embeddings.ProviderConfig = ProviderConfig{Provider: providerGemini}
	r, err := NewLocalRouter(cfg.WithKeys(cloudKeyFor(providerGemini, "test")))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.binding().providers(), providerGemini) || r.ServesOnlyFake() {
		t.Fatal("missing the embedding provider when its model defaults")
	}
}

func TestSavedGeminiGatewaysKeepBothPrivateMailRequestsOnTheirOwnHosts(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Profile = ProfileCloudFrontier
	cfg.Tiers[TierCheapCloud] = ProviderConfig{Provider: providerGemini, Model: gemini38Flash, BaseURL: "https://example.org/review"}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionModel}
	if StoredShape(cfg).PlanFor(TaskMailAssessment).Decisions != nil {
		t.Fatal("one gateway must not cause a request to a default host")
	}
	cfg.PremiumDecisions.BaseURL = "https://example.org/decisions"
	plan := StoredShape(cfg).PlanFor(TaskMailAssessment)
	if plan.Decisions == nil || plan.Decisions.BaseURL != cfg.PremiumDecisions.BaseURL || plan.Tiers[TierCheapCloud].BaseURL != "https://example.org/review" {
		t.Fatal("persisting both provider entries lost a gateway")
	}
}

// Two gateways at different hosts would send one private message to both, so
// mail stays off and its row says why.
func TestMailRefusesADecisionModelAndAReviewTierAtTwoHosts(t *testing.T) {
	for name, review := range map[string]ProviderConfig{
		"a second compatible host": {Provider: providerOpenAICompatible, Model: "some-model", BaseURL: "https://api.other-host.example/v1"},
		"a Gemini gateway":         {Provider: providerGemini, Model: gemini38Flash, BaseURL: "https://proxy.example.org/g"},
	} {
		cfg := FakeRoutingConfig()
		cfg.Profile = ProfileCloudFrontier
		cfg.Tiers[TierCheapCloud] = review
		cfg.PremiumDecisions = &DecisionsConfig{Provider: providerJevCompatible, Model: "typesafe/jev-1.13", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
		var refused mailBindingError
		if err := StoredShape(cfg).MailBindingProblem(); !errors.As(err, &refused) || refused.skip != DecisionSkipSplitMailHosts {
			t.Errorf("%s: mail bound across two hosts, or refused for another reason: %v", name, err)
		}
	}
}
