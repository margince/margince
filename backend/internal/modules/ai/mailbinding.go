// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"fmt"
	"slices"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// The Gemini pair is the one certified for mail assessment. A document written
// before the pair could be chosen keeps it (withGeminiMailPair).
const (
	GeminiMailDecisionModel = geminiDecisionTwo
	GeminiMailReviewModel   = geminiHydrogen
)

// TierMailReview names the mail review lane on a trace row. Only mail
// assessment's own ladder walks it, and no tier binding names it.
const TierMailReview Tier = "mail_review"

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

// withGeminiMailPair binds the Gemini pair for a document that names neither
// mail model. It keeps the profile and providers that served the pair before
// it could be chosen. A save then stores it like any other choice.
func (cfg RoutingConfig) withGeminiMailPair() RoutingConfig {
	if cfg.PremiumDecisions != nil || cfg.MailReview != nil || !cfg.servedGeminiMailPair() {
		return cfg
	}
	cfg.PremiumDecisions = &DecisionsConfig{Provider: providerGeminiDecision, Model: GeminiMailDecisionModel}
	cfg.MailReview = &ProviderConfig{Provider: providerGemini, Model: GeminiMailReviewModel}
	return cfg
}

// An API key alone is not permission to send mail to another provider.
// Providers can also be named without using either one on a shared tier.
// holdsOnlyTheGeminiMailPair reports that cfg's Premium decision and mail
// review lanes are the pair withGeminiMailPair fills, and nothing an operator chose.
func (cfg RoutingConfig) holdsOnlyTheGeminiMailPair() bool {
	if cfg.PremiumDecisions == nil || cfg.MailReview == nil {
		return false
	}
	bare := cfg
	bare.PremiumDecisions, bare.MailReview = nil, nil
	filled := bare.withGeminiMailPair()
	return filled.PremiumDecisions != nil &&
		filled.PremiumDecisions.Provider == cfg.PremiumDecisions.Provider && filled.PremiumDecisions.Model == cfg.PremiumDecisions.Model &&
		filled.MailReview.Provider == cfg.MailReview.Provider && filled.MailReview.Model == cfg.MailReview.Model
}

func (cfg RoutingConfig) servedGeminiMailPair() bool {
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

// mailPlanOrReason is mail assessment's own binding: the decision tier it is
// asked on and the review model only it uses. The two are one choice, so a
// pair split across hosts is not bound, and the error says why.
func (cfg RoutingConfig) mailPlanOrReason() (RoutingConfig, error) {
	tier := cfg.DecisionTierOf(TaskMailAssessment)
	plan := RoutingConfig{
		Profile:       cfg.Profile,
		TaskLadders:   map[Task][]Tier{TaskMailAssessment: {TierMailReview}},
		TaskDecisions: map[Task]DecisionTier{TaskMailAssessment: tier},
	}
	resolved := cfg.canonical().resolveProviders()
	decision, review := resolved.DecisionsOn(tier), resolved.MailReview
	if decision == nil {
		return plan, mailBindingError{DecisionSkipUnbound, fmt.Sprintf("ai: private mail assessment asks the %s decision model, and none is bound", tier)}
	}
	if review == nil {
		return plan, mailBindingError{DecisionSkipNoMailReview, "ai: private mail assessment needs a mail review model"}
	}
	if cfg.Profile == ProfileEUHosted && providerIsVendorHosted(decision.Provider) {
		return plan, mailBindingError{DecisionSkipMailOutsideEU, fmt.Sprintf(
			"ai: profile eu_hosted keeps private mail in the EU, and %s hosts its decision model in no EU region", decision.Provider)}
	}
	if err := sameMailHost(*decision, *review); err != nil {
		return plan, err
	}
	// A host spelled as its compiled default dials as the empty one, so writing
	// the defaults out does not count as a new pair.
	pairDecision, pairReview := *decision, *review
	if sameHost(pairDecision.Provider, pairDecision.BaseURL, "") {
		pairDecision.BaseURL = ""
	}
	if sameHost(pairReview.Provider, pairReview.BaseURL, "") {
		pairReview.BaseURL = ""
	}
	plan.Tiers = map[Tier]ProviderConfig{TierMailReview: pairReview}
	plan.Decisions = &pairDecision
	return plan, nil
}

// sameMailHost refuses a pair whose halves would send one private message to
// two hosts, reading an unset host as the provider's compiled default. Two
// gateways the operator set are the operator's own boundary, so they pass.
func sameMailHost(decision DecisionsConfig, review ProviderConfig) error {
	decisionHost := mailHost(decision.Provider, decision.BaseURL)
	reviewHost := mailHost(review.Provider, review.BaseURL)
	bothGateways := !sameHost(decision.Provider, decision.BaseURL, "") && !sameHost(review.Provider, review.BaseURL, "")
	if decisionHost != "" && (decisionHost == reviewHost || bothGateways) {
		return nil
	}
	return mailBindingError{DecisionSkipSplitMailHosts, fmt.Sprintf(
		"ai: private mail assessment sends one message to one host, and its decision model answers at %q while its review model answers at %q",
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
	sent     sentSnapshots
	review   model.Client
	decision *decisionLane
	meta     map[Tier]routeMeta
}

func (plan RoutingConfig) bindMail(keys config.Lookup) (*mailClients, error) {
	if plan.Decisions == nil {
		return nil, errors.New("ai: bind a decision model and a review model on one host for private mail assessment")
	}
	review := plan.Tiers[TierMailReview]
	if err := ValidateTierBinding(plan.Profile, TierMailReview, review); err != nil {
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
		TierMailReview: {provider: review.Provider, model: review.Model, baseURL: review.BaseURL},
		decision.tier:  decision.meta,
	}
	return &mailClients{review: client, decision: decision, meta: meta}, nil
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
	mail.ladders = map[Task][]Tier{task: {TierMailReview}}
	if b.mail != nil {
		mail.sent = &b.mail.sent
		mail.clients = map[Tier]model.Client{TierMailReview: b.mail.review}
		mail.decisions, mail.routeMeta = b.mail.decision, b.mail.meta
	}
	return &mail
}

// validateMailReview holds the review model to the bar of a chat tier: it
// reads the same message, so the profile's residency rules bind it alike.
func (cfg RoutingConfig) validateMailReview() error {
	review := cfg.MailReview
	if review == nil {
		return nil
	}
	if review.Model == "" {
		return errors.New("ai: routing config: the mail review lane names no model")
	}
	return ValidateTierBinding(cfg.Profile, TierMailReview, *review)
}
