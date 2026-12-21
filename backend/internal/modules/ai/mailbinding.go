// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"fmt"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// PlanFor resolves the models and hosts task is served by, for previews and
// certification. Decisions is the lane task is asked on.
func (cfg RoutingConfig) PlanFor(task Task) RoutingConfig {
	if task == TaskMailAssessment {
		return cfg.mailPlan()
	}
	cfg = cfg.canonical().resolveProviders()
	cfg.applyUpstreamDefaults()
	cfg.Decisions = cfg.DecisionsFor(task)
	return cfg
}

// MailRoutingChanged lets the watcher see mail-only changes without
// invalidating stored briefs whose models did not change.
func (r *Router) MailRoutingChanged(cfg RoutingConfig) bool {
	current, plan := r.binding(), cfg.mailPlan()
	if current.mailSnapshot.RoutingConfigHash != digestJSON(plan) {
		return true
	}
	if current.mailErr == nil || plan.Decisions == nil {
		return false
	}
	// A transient key read can recover without changing its sealed reference.
	// Rebinding while it is still missing would flush every task's cache.
	_, err := plan.bindMail(cfg.keys)
	return err == nil
}

// MailBindingProblem is why mail assessment cannot run under cfg, or nil when
// its pair binds.
func (cfg RoutingConfig) MailBindingProblem() error {
	_, err := cfg.mailPlanOrReason()
	return err
}

func (cfg RoutingConfig) mailPlan() RoutingConfig {
	plan, _ := cfg.mailPlanOrReason()
	return plan
}

// mailPlanOrReason is mail assessment's own binding. It asks the model of its
// decision tier, and reviews on the first tier of its ladder at that host.
// A private message goes to one host, so a ladder with no tier there is not
// bound, and the error says why.
func (cfg RoutingConfig) mailPlanOrReason() (RoutingConfig, error) {
	tier := cfg.DecisionTierOf(TaskMailAssessment)
	plan := RoutingConfig{
		Profile:       cfg.Profile,
		TaskDecisions: map[Task]DecisionTier{TaskMailAssessment: tier},
	}
	resolved := cfg.canonical().resolveProviders()
	decision := resolved.DecisionsOn(tier)
	if decision == nil {
		return plan, mailBindingError{DecisionSkipUnbound, fmt.Sprintf("ai: private mail assessment asks the %s decision model, and none is bound", tier)}
	}
	if cfg.Profile == ProfileEUHosted && providerIsVendorHosted(decision.Provider) {
		return plan, mailBindingError{DecisionSkipMailOutsideEU, fmt.Sprintf(
			"ai: profile eu_hosted keeps private mail in the EU, and %s hosts its decision model in no EU region", decision.Provider)}
	}
	reviewTier, review, err := resolved.mailReviewRung(*decision)
	if err != nil {
		return plan, err
	}
	// A host spelled as its compiled default dials as the empty one, so writing
	// the defaults out does not count as a new pair.
	pairDecision, pairReview := *decision, review
	if sameHost(pairDecision.Provider, pairDecision.BaseURL, "") {
		pairDecision.BaseURL = ""
	}
	if sameHost(pairReview.Provider, pairReview.BaseURL, "") {
		pairReview.BaseURL = ""
	}
	plan.TaskLadders = map[Task][]Tier{TaskMailAssessment: {reviewTier}}
	plan.Tiers = map[Tier]ProviderConfig{reviewTier: pairReview}
	plan.Decisions = &pairDecision
	return plan, nil
}

// mailReviewRung is the first tier of mail assessment's ladder whose model
// answers on the decision model's host. Mail never falls back to another
// rung, so the review is that one tier.
func (cfg RoutingConfig) mailReviewRung(decision DecisionsConfig) (Tier, ProviderConfig, error) {
	var split error
	for _, tier := range cfg.Ladder(TaskMailAssessment) {
		review, bound := cfg.Tiers[tier]
		if !bound || review.Model == "" {
			continue
		}
		if split = sameMailHost(decision, review); split == nil {
			return tier, review, nil
		}
	}
	if split == nil {
		split = mailBindingError{DecisionSkipUnbound, "ai: private mail assessment's ladder binds no tier to review on"}
	}
	return "", ProviderConfig{}, split
}

// sameMailHost refuses a review tier that would send one private message to a
// second host, reading an unset host as the provider's compiled default.
func sameMailHost(decision DecisionsConfig, review ProviderConfig) error {
	decisionHost := mailHost(decision.Provider, decision.BaseURL)
	reviewHost := mailHost(review.Provider, review.BaseURL)
	if decisionHost != "" && decisionHost == reviewHost {
		return nil
	}
	return mailBindingError{DecisionSkipSplitMailHosts, fmt.Sprintf(
		"ai: private mail assessment sends one message to one host, and its decision model answers at %q while its review tier answers at %q",
		decisionHost, reviewHost)}
}

// mailBindingError is why mail assessment is not bound; skip is the reason its
// feature row reports.
type mailBindingError struct{ skip, message string }

func (e mailBindingError) Error() string { return e.message }

func mailHost(provider, baseURL string) string {
	if baseURL == "" {
		baseURL = compiledHost(provider)
	}
	host, err := hostOf(baseURL)
	if err != nil {
		return ""
	}
	return host
}

type mailClients struct {
	sent       sentSnapshots
	review     model.Client
	reviewTier Tier
	decision   *decisionLane
	meta       map[Tier]routeMeta
}

func (plan RoutingConfig) bindMail(keys config.Lookup) (*mailClients, error) {
	if plan.Decisions == nil {
		return nil, errors.New("ai: bind a decision model, and a tier of the mail task on its host, for private mail assessment")
	}
	reviewTier := plan.Ladder(TaskMailAssessment)[0]
	review := plan.Tiers[reviewTier]
	if err := ValidateTierBinding(plan.Profile, reviewTier, review); err != nil {
		return nil, err
	}
	if err := ValidateDecisionsLane(plan.Profile, *plan.Decisions); err != nil {
		return nil, err
	}
	client, err := SelectBrain(review, keys)
	if err != nil {
		return nil, err
	}
	decision, err := buildDecisionLaneOn(plan.Decisions, plan.DecisionTierOf(TaskMailAssessment), keys)
	if err != nil {
		return nil, err
	}
	meta := map[Tier]routeMeta{
		reviewTier:    {provider: review.Provider, model: review.Model, baseURL: review.BaseURL},
		decision.tier: decision.meta,
	}
	return &mailClients{review: client, reviewTier: reviewTier, decision: decision, meta: meta}, nil
}

// The snapshot cache is keyed by tier and call settings. Sharing it with
// other tasks could attribute a private review to their broker settings.
// A decision task on another tier than the default sees that tier's lane.
func (r *Router) bindingFor(task Task) *binding {
	b := r.binding()
	if task != TaskMailAssessment {
		if lane := b.decisionLanes.on(b.decisionTiers[task]); lane != b.decisions {
			view := *b
			view.decisions = lane
			return &view
		}
		return b
	}
	mail := *b
	mail.configSnapshot, mail.configHash, mail.sent = b.mailSnapshot, b.mailSnapshot.Hash, nil
	mail.clients, mail.decisions, mail.routeMeta, mail.tierRouting = nil, nil, nil, nil
	mail.ladders = map[Task][]Tier{task: nil}
	if b.mail != nil {
		mail.ladders[task] = []Tier{b.mail.reviewTier}
		mail.sent = &b.mail.sent
		mail.clients = map[Tier]model.Client{b.mail.reviewTier: b.mail.review}
		mail.decisions, mail.routeMeta = b.mail.decision, b.mail.meta
	}
	return &mail
}
