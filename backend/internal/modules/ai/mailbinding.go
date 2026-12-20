// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"slices"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// PlanFor resolves the models and hosts for previews and certification.
// A task with its own models must never inherit a shared candidate.
func (cfg RoutingConfig) PlanFor(task Task) RoutingConfig {
	if task == TaskMailAssessment {
		return cfg.mailPlan()
	}
	cfg = cfg.canonical().resolveProviders()
	cfg.applyUpstreamDefaults()
	return cfg
}

// An API key alone is not permission to send mail to another provider.
// Providers can also be named without using either one on a shared tier.
func (cfg RoutingConfig) mailProviders() bool {
	if cfg.Profile != ProfileCloudFrontier || !slices.Contains(cfg.Ladder(TaskMailAssessment), TierPremium) {
		return false
	}
	_, chat := cfg.Providers[providerGemini]
	_, decisions := cfg.Providers[providerGeminiDecision]
	return cfg.geminiChat() || chat && decisions
}

func (cfg RoutingConfig) geminiChat() bool {
	for _, lane := range cfg.Tiers {
		if lane.Provider == providerGemini {
			return true
		}
	}
	return false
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

// The review and the decision are one choice. A custom gateway for just one
// wire must not send the other half of a private message to a default host.
func (cfg RoutingConfig) mailPlan() RoutingConfig {
	plan := RoutingConfig{Profile: cfg.Profile}
	if !cfg.mailProviders() {
		return plan
	}
	hosts := cfg.canonical().Providers
	review := ProviderConfig{Provider: providerGemini, Model: MailReviewModel, BaseURL: hosts[providerGemini].BaseURL}
	decision := DecisionsConfig{Provider: providerGeminiDecision, Model: MailDecisionModel, BaseURL: hosts[providerGeminiDecision].BaseURL}
	reviewDefault := sameHost(review.Provider, review.BaseURL, "")
	if reviewDefault != sameHost(decision.Provider, decision.BaseURL, "") {
		return plan
	}
	if reviewDefault {
		review.BaseURL, decision.BaseURL = "", ""
	}
	plan.Tiers = map[Tier]ProviderConfig{TierPremium: review}
	plan.Decisions = &decision
	return plan
}

type mailClients struct {
	sent     sentSnapshots
	review   model.Client
	decision *decisionLane
	meta     map[Tier]routeMeta
}

func (plan RoutingConfig) bindMail(keys config.Lookup) (*mailClients, error) {
	if plan.Decisions == nil {
		return nil, errors.New("ai: configure both Gemini providers for private mail assessment")
	}
	review := plan.Tiers[TierPremium]
	if err := ValidateTierBinding(plan.Profile, TierPremium, review); err != nil {
		return nil, err
	}
	if err := plan.validateDecisionsLane(); err != nil {
		return nil, err
	}
	client, err := SelectBrain(review, keys)
	if err != nil {
		return nil, err
	}
	decisions, err := plan.WithKeys(keys).buildDecisionLane()
	if err != nil {
		return nil, err
	}
	return &mailClients{
		review:   trackClient(client, review.Provider, sharedProviderHealth),
		decision: decisions, meta: embedInclusiveMeta(plan),
	}, nil
}

// The snapshot cache is keyed by tier and call settings. Sharing it with
// other tasks could attribute a private review to their broker settings.
func (r *Router) bindingFor(task Task) *binding {
	b := r.binding()
	if task != TaskMailAssessment {
		return b
	}
	mail := *b
	mail.configSnapshot, mail.configHash, mail.sent = b.mailSnapshot, b.mailSnapshot.Hash, nil
	mail.clients, mail.decisions, mail.routeMeta, mail.tierRouting = nil, nil, nil, nil
	mail.ladders = map[Task][]Tier{task: {TierPremium}}
	if b.mail != nil {
		mail.sent = &b.mail.sent
		mail.clients = map[Tier]model.Client{TierPremium: b.mail.review}
		mail.decisions, mail.routeMeta = b.mail.decision, b.mail.meta
	}
	return &mail
}
