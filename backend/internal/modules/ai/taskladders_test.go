// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// reorderedRouting binds every tier to the fake and reorders agent_loop's
// ladder as the Gemini presets do.
const reorderedRouting = `
tiers:
  local_small: {provider: fake}
  cheap_cloud: {provider: fake}
  premium: {provider: fake}
  frontier: {provider: fake}
task_ladders:
  agent_loop: [premium, cheap_cloud]
embeddings: {provider: fake}
profile: eu_hosted
`

// A config's reordering moves the one task it names, and every other task
// keeps its contract order.
func TestATaskLadderOrderMovesOnlyTheTaskItNames(t *testing.T) {
	cfg, err := ParseRouting([]byte(reorderedRouting))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.Ladder(TaskAgentLoop), []Tier{TierPremium, TierCheapCloud}; !slices.Equal(got, want) {
		t.Errorf("agent_loop walks %v, want %v", got, want)
	}
	for _, task := range AllTasks() {
		if task != TaskAgentLoop && task != TaskHomeReview && !slices.Equal(cfg.Ladder(task), TaskLadder(task)) {
			t.Errorf("%s walks %v, want its contract order %v", task, cfg.Ladder(task), TaskLadder(task))
		}
	}
}

// The router answers the reordered task on the rung the config puts first.
func TestTheRouterWalksTheConfigsOrder(t *testing.T) {
	cfg, err := ParseRouting([]byte(reorderedRouting))
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewLocalRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, info, err := router.Complete(wsContext(t), TaskAgentLoop, model.Request{
		Subjects: model.AboutNoContact("a scheduled run"), Messages: []model.Message{{Role: "user", Content: "hi"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if info.Tier != TierPremium {
		t.Errorf("agent_loop answered on %s, want premium", info.Tier)
	}
}

func TestConfiguredSingleRungDoesNotFallBackAfterProviderError(t *testing.T) {
	cfg, err := ParseRouting([]byte(strings.Replace(reorderedRouting, "[premium, cheap_cloud]", "[premium]", 1)))
	if err != nil {
		t.Fatal(err)
	}
	calls := &fakeCallStore{}
	router := assembleRouter(map[Tier]model.Client{
		TierPremium:    stubClient{err: errors.New("premium down")},
		TierCheapCloud: stubClient{resp: model.Response{Text: "cheap answer"}},
	}, nil, ProfileCloudFrontier, stubMeter{}, unlimitedBudget{}, calls, nil, false, nil)
	router.install(router.binding().withConfig(cfg, nil))
	_, _, err = router.Complete(wsContext(t), TaskAgentLoop, model.Request{
		Subjects: model.AboutNoContact("a scheduled run"), Messages: []model.Message{{Role: "user", Content: "hi"}},
	})
	if err == nil || len(calls.recorded) != 1 || calls.recorded[0].Tier != TierPremium {
		t.Fatalf("premium-only task must fail on the sole attempt, got %v with %+v", err, calls.recorded)
	}
}

func TestTheBudgetPolicyCanDemoteASingleRung(t *testing.T) {
	order := []Tier{TierPremium}
	got, degraded, err := budgetLadder(TaskSiteExtract, order, BandDegraded, time.Time{})
	if err != nil || !degraded || !slices.Equal(got, []Tier{TierCheapCloud}) {
		t.Fatalf("budget degradation returned %v, %v, %v", got, degraded, err)
	}
}

// The scheduled agent never drops to the cheap tier on a budget alone, and the
// answer says no degradation happened.
func TestTheScheduledAgentKeepsItsLadderWhileTheBudgetIsDegraded(t *testing.T) {
	for _, order := range [][]Tier{{TierPremium}, {TierPremium, TierCheapCloud}} {
		got, degraded, err := budgetLadder(TaskAgentLoop, order, BandDegraded, time.Time{})
		if err != nil || degraded || !slices.Equal(got, order) {
			t.Errorf("a degraded budget moved agent_loop from %v to %v, %v, %v", order, got, degraded, err)
		}
	}
}

// An order naming no task, or other than the task's own rungs, is refused.
func TestATaskLadderRequiresDistinctRungsFromARealTask(t *testing.T) {
	for name, order := range map[string]string{
		"an unknown task":    "  no_such_task: [premium, cheap_cloud]",
		"a rung it lacks":    "  agent_loop: [frontier, cheap_cloud]",
		"no rungs":           "  agent_loop: []",
		"a rung named twice": "  agent_loop: [premium, premium, cheap_cloud]",
	} {
		raw := strings.Replace(reorderedRouting, "  agent_loop: [premium, cheap_cloud]", order, 1)
		if _, err := ParseRouting([]byte(raw)); err == nil || !strings.Contains(err.Error(), "task_ladders") {
			t.Errorf("%s: err = %v, want a task_ladders refusal", name, err)
		}
	}
}

// A binding that orders a retired task still loads from the store. It also
// passes the check the environment value takes, and keeps the other orders. An
// unknown name that was never a task is still refused.
func TestAnOrderOfARetiredTaskLoadsAndAnUnknownOneIsRefused(t *testing.T) {
	cfg, err := ParseRouting([]byte(reorderedRouting))
	if err != nil {
		t.Fatal(err)
	}
	stored := cfg
	stored.TaskLadders = map[Task][]Tier{
		TaskAgentLoop:     cfg.Ladder(TaskAgentLoop),
		"extension_task":  {TierPremium, TierCheapCloud},
		TaskSignalExtract: {TierFrontier},
	}

	loaded, err := FromStored(stored, nil)
	if err != nil {
		t.Fatalf("FromStored refused an order of a retired task: %v", err)
	}
	if !slices.Equal(loaded.Ladder(TaskSignalExtract), []Tier{TierPremium}) || !slices.Equal(stored.Ladder(TaskSignalExtract), []Tier{TierFrontier}) {
		t.Error("loading the former extraction order must select premium without changing the saved binding")
	}
	if _, kept := loaded.TaskLadders["extension_task"]; kept {
		t.Error("the retired task's order was kept")
	}
	if got, want := loaded.Ladder(TaskAgentLoop), []Tier{TierPremium, TierCheapCloud}; !slices.Equal(got, want) {
		t.Errorf("agent_loop walks %v after the load, want %v", got, want)
	}
	if _, still := stored.TaskLadders["extension_task"]; !still {
		t.Error("the load changed the stored document it was handed")
	}
	if err := validateStoredRouting(stored); err != nil {
		t.Errorf("the setting's check refused an order of a retired task: %v", err)
	}

	typo := cfg
	typo.TaskLadders = map[Task][]Tier{"agent_lop": {TierPremium, TierCheapCloud}}
	if _, err := FromStored(typo, nil); err == nil || !strings.Contains(err.Error(), "task_ladders") {
		t.Errorf("loading an unknown task's order: err = %v, want a task_ladders refusal", err)
	}
	if err := validateStoredRouting(typo); err == nil || !strings.Contains(err.Error(), "task_ladders") {
		t.Errorf("saving an unknown task's order: err = %v, want a task_ladders refusal", err)
	}
}

// An installation bound tier for tier to a committed preset takes its task
// order. One bound otherwise, or already ordering its tasks, keeps its own.
func TestAStockBindingAdoptsItsPresetsTaskOrderAndACustomOneDoesNot(t *testing.T) {
	stock, err := ParsePreset([]byte(stockPresets["gemini_cloud.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	installed := stock
	installed.TaskLadders = nil
	adopted, ok := installed.WithStockTaskLadders()
	if !ok || !maps.EqualFunc(adopted.TaskLadders, stock.TaskLadders, slices.Equal) {
		t.Fatalf("stock Gemini adopted %v (%v), want %v", adopted.TaskLadders, ok, stock.TaskLadders)
	}

	vertex, err := ParsePreset([]byte(stockPresets["gemini_vertex_eu.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	vertex.TaskLadders = nil
	for tier, binding := range vertex.Tiers {
		binding.Location = "europe-west4"
		vertex.Tiers[tier] = binding
	}
	if _, ok := vertex.WithStockTaskLadders(); !ok {
		t.Error("a stock Vertex install at a location of its own did not adopt its preset's order")
	}

	customised := stock
	customised.TaskLadders = nil
	customised.Tiers = maps.Clone(stock.Tiers)
	premium := customised.Tiers[TierPremium]
	premium.Model = "gemini-3.1-flash-lite"
	customised.Tiers[TierPremium] = premium
	if got, ok := customised.WithStockTaskLadders(); ok || len(got.TaskLadders) > 0 {
		t.Errorf("a customised install adopted %v", got.TaskLadders)
	}

	ordered := stock
	ordered.TaskLadders = map[Task][]Tier{TaskAgentLoop: TaskLadder(TaskAgentLoop)}
	got, ok := ordered.WithStockTaskLadders()
	if ok || !maps.EqualFunc(got.TaskLadders, ordered.TaskLadders, slices.Equal) {
		t.Errorf("an install ordering one task itself was given %v; it adopts no part of the stock order", got.TaskLadders)
	}
}

// Settings' lead tier and the call flow read the order the router walks. A
// preset that reorders a task shows the rung its calls are first sent to.
func TestTheLeadTierAndTheCallFlowReadTheRoutersOrder(t *testing.T) {
	stock, err := ParsePreset([]byte(stockPresets["gemini_cloud.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range FeatureRoutes(stock, stock, BandNormal) {
		if row.Task == string(TaskAgentLoop) && row.LeadingTier != string(TierPremium) {
			t.Errorf("agent_loop leads on %s in Settings, but the router sends it to premium first", row.LeadingTier)
		}
	}
	order := stock.Ladder(TaskAgentLoop)
	steps := []FlowStep{{Tier: TierCheapCloud}, {Tier: TierPremium}, {Decision: true}}
	slices.SortStableFunc(steps, func(a, b FlowStep) int { return routeOrder(order, a) - routeOrder(order, b) })
	if !steps[0].Decision || steps[1].Tier != TierPremium || steps[2].Tier != TierCheapCloud {
		t.Errorf("the flow %v must put the removed fallback last", steps)
	}
	router := assembleRouter(map[Tier]model.Client{}, NewFakeClient(), ProfileCloudFrontier, &memMeter{}, StaticBudget(100),
		&fakeCallStore{}, map[Tier]routeMeta{}, false, nil)
	router.install(router.binding().withConfig(stock, nil))
	if got := router.TaskOrder(TaskAgentLoop); !slices.Equal(got, order) {
		t.Errorf("the router walks agent_loop %v, want %v", got, order)
	}
}

// A binding two committed presets share, ordering its tasks two ways, adopts
// neither; nor does one whose matching preset orders nothing.
func TestAnAmbiguousOrEmptyStockOrderIsNotAdopted(t *testing.T) {
	stock, err := ParsePreset([]byte(stockPresets["gemini_cloud.yaml"]))
	if err != nil {
		t.Fatal(err)
	}
	installed := stock
	installed.TaskLadders = nil
	original := stockPresets
	t.Cleanup(func() { stockPresets = original })

	twin := strings.Replace(original["gemini_cloud.yaml"], "nl_search: [premium, cheap_cloud]", "", 1)
	stockPresets = map[string]string{"a.yaml": original["gemini_cloud.yaml"], "b.yaml": twin}
	if got, ok := installed.WithStockTaskLadders(); ok {
		t.Errorf("two presets ordering this binding differently adopted %v", got.TaskLadders)
	}

	unordered := taskLaddersBlock.ReplaceAllString(original["gemini_cloud.yaml"], "")
	if strings.Contains(unordered, "task_ladders") {
		t.Fatal("the stand-in preset still orders its tasks")
	}
	stockPresets = map[string]string{"a.yaml": unordered}
	if got, ok := installed.WithStockTaskLadders(); ok {
		t.Errorf("a preset ordering nothing was adopted as a change: %v", got.TaskLadders)
	}

	// A twin that orders nothing is a rival too: the install may have chosen it.
	stockPresets = map[string]string{"a.yaml": unordered, "b.yaml": original["gemini_cloud.yaml"]}
	if got, ok := installed.WithStockTaskLadders(); ok {
		t.Errorf("a binding shared with a preset that orders nothing adopted %v", got.TaskLadders)
	}
}

// taskLaddersBlock is a preset's task_ladders key and every rung order under it.
var taskLaddersBlock = regexp.MustCompile(`(?m)^ *task_ladders:\n(?: {6}\w+: \[[a-z_, ]+\]\n)+`)

func TestExtractionAndHomeKeepSeparateTiersUntilTheBudgetQueuesBoth(t *testing.T) {
	for task, tier := range map[Task]Tier{TaskSignalExtract: TierPremium, TaskHomeReview: TierFrontier} {
		order := (RoutingConfig{}).Ladder(task)
		for _, band := range []string{BandNormal, BandDegraded} {
			got, degraded, err := budgetLadder(task, order, band, time.Time{})
			if err != nil || degraded || !slices.Equal(got, []Tier{tier}) {
				t.Errorf("%s on %s budget routed to %v, degraded %v, err %v", task, band, got, degraded, err)
			}
		}
		if got, _, err := budgetLadder(task, order, BandQueued, time.Time{}); len(got) != 0 || !errors.Is(err, ErrBudgetDeferred) {
			t.Errorf("%s on exhausted budget routed to %v, err %v", task, got, err)
		}
	}
}

func TestMissingPremiumDoesNotSpendFrontierOnExtraction(t *testing.T) {
	cfg, err := ParseRouting([]byte(reorderedRouting))
	if err != nil {
		t.Fatal(err)
	}
	delete(cfg.Tiers, TierPremium)
	if plan, blocked := boundPlan(cfg, TaskSignalExtract, BandNormal); len(plan) != 0 || blocked {
		t.Fatalf("unconfigured extraction got plan %v, budget blocked %t", plan, blocked)
	}
	if plan, _ := boundPlan(cfg, TaskHomeReview, BandNormal); len(plan) != 1 || plan[0].tier != TierFrontier {
		t.Errorf("Home routed to %v", plan)
	}
}

func TestHomeReviewPreviewAndDispatchAgree(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(RoutingConfig)
		want   Tier
	}{
		{"matched models", func(RoutingConfig) {}, TierPremium},
		{"operator pin", func(cfg RoutingConfig) { cfg.TaskLadders[TaskHomeReview] = []Tier{TierFrontier} }, TierFrontier},
		{"custom provider host", func(cfg RoutingConfig) {
			cfg.Providers[providerGemini] = ProviderSettings{BaseURL: "https://custom.example"}
		}, TierFrontier},
		{"high tier thinking", func(cfg RoutingConfig) {
			cfg.Tiers[TierPremium] = ProviderConfig{Provider: providerGemini, Model: gemini38Flash, ThinkingLevel: "high"}
		}, TierPremium},
		{"model resource name", func(cfg RoutingConfig) {
			cfg.Tiers[TierPremium] = ProviderConfig{Provider: providerGemini, Model: "models/" + gemini38Flash, ThinkingLevel: effortLow}
		}, TierPremium},
		{"different frontier", func(cfg RoutingConfig) {
			cfg.Tiers[TierFrontier] = ProviderConfig{Provider: providerGemini, Model: "other"}
		}, TierFrontier},
		{"different premium", func(cfg RoutingConfig) {
			cfg.Tiers[TierPremium] = ProviderConfig{Provider: providerGemini, Model: "other"}
		}, TierFrontier},
		{"different endpoint", func(cfg RoutingConfig) {
			cfg.Tiers[TierFrontier] = ProviderConfig{Provider: providerGemini, Model: geminiHydrogen, BaseURL: "https://custom.example"}
		}, TierFrontier},
		{"different provider", func(cfg RoutingConfig) {
			cfg.Tiers[TierPremium] = ProviderConfig{Provider: providerGeminiVertex, Model: gemini38Flash}
		}, TierFrontier},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseRouting([]byte(reorderedRouting))
			if err != nil {
				t.Fatal(err)
			}
			cfg.Tiers[TierFrontier] = ProviderConfig{Provider: providerGemini, Model: geminiHydrogen}
			cfg.Tiers[TierPremium] = ProviderConfig{Provider: providerGemini, Model: gemini38Flash}
			cfg.Providers = make(map[string]ProviderSettings)
			tc.change(cfg)
			if leadingTierOf(cfg, TaskHomeReview) != tc.want || !slices.Contains(TaskLadder(TaskHomeReview), tc.want) {
				t.Fatalf("invalid leading tier for %s", tc.name)
			}
			b := (binding{}).withConfig(cfg, nil)
			order, ok := b.ladder(TaskHomeReview)
			if !ok || !slices.Equal(order, []Tier{tc.want}) {
				t.Fatalf("dispatch %v, want %s", order, tc.want)
			}
			for _, band := range []string{BandNormal, BandDegraded} {
				if plan, blocked := boundPlan(cfg, TaskHomeReview, band); blocked || len(plan) != 1 || plan[0].tier != tc.want {
					t.Fatalf("preview on %s: %v", band, plan)
				}
			}
			if plan, blocked := boundPlan(cfg, TaskHomeReview, BandQueued); !blocked || len(plan) != 0 {
				t.Fatal("queued review reached a model")
			}
		})
	}
}
