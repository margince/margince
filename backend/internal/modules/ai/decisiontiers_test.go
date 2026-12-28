// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// An installation with no decision model skips the decision step: every task
// that declares one walks its own ladder, and mail assessment is not attempted.
func TestNoDecisionModelSkipsTheDecisionStep(t *testing.T) {
	cfg := FakeRoutingConfig()
	r, err := NewLocalRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Unbind)
	for _, task := range DecisionTasks() {
		if cfg.PlanFor(task).Decisions != nil || r.bindingFor(task).decisions != nil {
			t.Errorf("%s is asked a decision model the installation does not bind", task)
		}
	}
	for _, row := range FeatureRoutes(cfg, cfg, BandNormal) {
		if row.Decides == nil || !*row.Decides {
			continue
		}
		if row.DecisionFirst || row.DecisionSkipReason == nil || *row.DecisionSkipReason != DecisionSkipUnbound {
			t.Errorf("%s: decision first %v, skip reason %v; want the ladder and %q", row.Task, row.DecisionFirst, row.DecisionSkipReason, DecisionSkipUnbound)
		}
	}
	req := triageLLMRequest
	req.Subjects = &model.Subjects{Activities: []ids.UUID{ids.NewV7()}}
	if _, _, err := r.Complete(wsContext(t), TaskMailAssessment, req); !errors.Is(err, ErrMailNotAttempted) {
		t.Fatalf("mail without its pair was attempted: %v", err)
	}
}

// A task moved to the Premium tier while only the Default model is bound walks
// its ladder. The Default model never answers in the Premium model's place.
func TestAnUnboundPremiumTierDoesNotBorrowTheDefaultModel(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Decisions = &DecisionsConfig{Provider: providerJev, Model: "jev-1.13.0"}
	cfg.TaskDecisions = map[Task]DecisionTier{TaskSiteTriage: DecisionTierPremium}
	r, err := NewLocalRouter(cfg.WithKeys(cloudKeyFor(providerJev, "test")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Unbind)
	if r.bindingFor(TaskSiteTriage).decisions != nil {
		t.Fatal("a Premium-tier task was asked the Default decision model")
	}
	if r.bindingFor(TaskCaptureCounterpartyVerdict).decisions == nil {
		t.Fatal("a Default-tier task lost the Default decision model")
	}
}

// A task moved to a bound Premium tier asks the Premium model. Its call is
// stamped on the Premium lane, so its figures stay on that row.
func TestAPremiumTierTaskAsksThePremiumModel(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Decisions = &DecisionsConfig{Provider: providerJevCompatible, Model: "typesafe/jev-1.13", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerJevCompatible, Model: "typesafe/jev-2", BaseURL: cfg.Decisions.BaseURL}
	cfg.TaskDecisions = map[Task]DecisionTier{TaskSiteTriage: DecisionTierPremium}
	decider := &scriptedDecider{replies: []decisionReply{answered("parked", 0.95)}}
	r, err := NewLocalRouter(cfg, WithFakeDecider(decider))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Unbind)
	out, info, err := r.Decide(wsContext(t), TaskSiteTriage, "triage", triageQuestion, triageLLMRequest, acceptAnything, floorGate)
	if err != nil || !out.Decided || info.Tier != TierDecidePremiumLane {
		t.Fatalf("outcome=%+v info=%+v err=%v, want an answer on the Premium lane", out, info, err)
	}
	if got := decider.calls[0].Model; got != "typesafe/jev-2" {
		t.Errorf("the decision model was asked as %q, want the Premium model", got)
	}
}

// A decision model bound only on the Premium tier counts as a bound lane. That
// holds for its key, its price sync, its key test and the stored check.
func TestAPremiumOnlyDecisionModelCountsAsABoundLane(t *testing.T) {
	atOpenRouter := FakeRoutingConfig()
	atOpenRouter.PremiumDecisions = &DecisionsConfig{Provider: providerJevCompatible, Model: "typesafe/jev-1.13", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	if lane, ok := targetsOf(atOpenRouter)[providerJevCompatible+"/typesafe/jev-1.13"]; !ok || lane != LaneDecisions {
		t.Errorf("the Premium model at OpenRouter is not a price-sync target: %v", targetsOf(atOpenRouter))
	}
	if got := boundDecisionLane(atOpenRouter, providerJevCompatible); got.Model != "typesafe/jev-1.13" {
		t.Errorf("the key test asks %+v, want the Premium model", got)
	}

	onGemini := FakeRoutingConfig()
	onGemini.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionTwo}
	if !slices.Contains(onGemini.CloudProvidersBound(), providerGemini) {
		t.Errorf("the Premium model's key is not demanded: %v", onGemini.CloudProvidersBound())
	}
	if (RoutingConfig{PremiumDecisions: &DecisionsConfig{Provider: "nonsense"}}).zero() {
		t.Error("a document binding only a Premium model reads as empty, so its shape goes unchecked")
	}
	if (RoutingConfig{TaskDecisions: map[Task]DecisionTier{TaskSiteTriage: DecisionTierPremium}}).zero() {
		t.Error("a document moving only a task's decision tier reads as empty")
	}
}

// A Premium decision model that cannot be built refuses the config, as the
// Default one does. So a save never reads as bound while it serves nothing.
func TestAPremiumDecisionModelWithNoKeyRefusesTheConfig(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: geminiDecisionTwo}
	if _, err := NewLocalRouter(cfg.WithKeys(func(string) string { return "" })); err == nil {
		t.Fatal("a Premium decision model with no key was bound")
	}
}

// A decision row reprices at the lane its task asks now. A task moved to an
// empty Premium tier asks none, so its old Default row is not priced there.
func TestADecisionRowRepricesAtTheLaneItsTaskAsksNow(t *testing.T) {
	cfg := FakeRoutingConfig()
	cfg.Decisions = &DecisionsConfig{Provider: providerJevCompatible, Model: "typesafe/jev-1.13", BaseURL: "https://openrouter.ai/api/alpha/decisions"}
	cfg.TaskDecisions = map[Task]DecisionTier{TaskSiteTriage: DecisionTierPremium}
	keyed := func(string) string { return "test" }
	r, err := NewLocalRouter(cfg.WithKeys(keyed))
	if err != nil {
		t.Fatal(err)
	}
	if ref, ok := r.ModelForTaskTier(TaskSiteTriage, TierDecideLane); ok {
		t.Errorf("a task on an empty Premium tier repriced its decision row at %+v", ref)
	}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerJevCompatible, Model: "typesafe/jev-2", BaseURL: cfg.Decisions.BaseURL}
	if r, err = NewLocalRouter(cfg.WithKeys(keyed)); err != nil {
		t.Fatal(err)
	}
	if ref, ok := r.ModelForTaskTier(TaskSiteTriage, TierDecideLane); !ok || ref.Model != "typesafe/jev-2" {
		t.Errorf("the decision row repriced at %+v, want the Premium model", ref)
	}
}

// A stored task tier survives an upgrade that retires the task or stops it
// deciding. A tier equal to the contract's is not kept as a pin. An unknown
// task or tier is still refused.
func TestStoredTaskDecisionsDropStaleEntriesAndRefuseUnknownOnes(t *testing.T) {
	keys := func(string) string { return "test" }
	stored := StoredShape(FakeRoutingConfig())
	stored.TaskDecisions = map[Task]DecisionTier{
		"extension_task":   DecisionTierPremium,
		TaskSummarize:      DecisionTierPremium,
		TaskMailAssessment: DecisionTierPremium,
		TaskSiteTriage:     DecisionTierPremium,
	}
	cfg, err := FromStored(stored, keys)
	if err != nil {
		t.Fatalf("a stale task tier refused the stored binding: %v", err)
	}
	if want := map[Task]DecisionTier{TaskSiteTriage: DecisionTierPremium}; !maps.Equal(cfg.TaskDecisions, want) {
		t.Errorf("kept %v, want %v", cfg.TaskDecisions, want)
	}
	for name, entry := range map[string]map[Task]DecisionTier{
		"an unknown task": {"no_such_task": DecisionTierPremium},
		"an unknown tier": {TaskSiteTriage: "gold"},
	} {
		stored.TaskDecisions = entry
		if _, err := FromStored(stored, keys); err == nil {
			t.Errorf("%s was stored", name)
		}
	}
}
