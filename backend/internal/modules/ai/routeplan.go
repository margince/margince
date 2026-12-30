// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"reflect"
	"slices"
	"time"

	aiapi "github.com/margince/margince/backend/internal/contracts/ai"
)

// holdsLadderWhenDegraded names the tasks that keep their own ladder while the
// budget is degraded. The scheduled agent reads record text nobody reviews, and
// on the cheap tier a line planted in a record reached its findings.
// Extracted events enter the record directly, so a low budget must not
// send the thread to a cheaper model.
var holdsLadderWhenDegraded = map[Task]bool{
	TaskAgentLoop:     true,
	TaskHomeReview:    true,
	TaskSignalExtract: true,
}

func budgetLadder(task Task, ladder []Tier, band string, now time.Time) ([]Tier, bool, error) {
	switch band {
	case BandQueued:
		if taskExecutionModes[task] == ExecutionModeBackground {
			next := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, time.UTC)
			return nil, false, &BudgetDeferralError{Task: task, NextAttemptAt: next}
		}
		return []Tier{TierLocalSmall}, true, nil
	case BandDegraded:
		// A cheaper review would change both the verdict and its evidence.
		if task == TaskMailAssessment {
			return nil, false, ErrBudgetDeferred
		}
		if holdsLadderWhenDegraded[task] {
			return ladder, false, nil
		}
		out := make([]Tier, 0, len(ladder))
		for _, tier := range ladder {
			demoted := degradeTo[tier]
			if len(out) == 0 || out[len(out)-1] != demoted {
				out = append(out, demoted)
			}
		}
		return out, true, nil
	default:
		return ladder, false, nil
	}
}

func profileLadder(profile Profile, hasLarge bool, ladder []Tier) []Tier {
	if profile != ProfileSovereign {
		return ladder
	}
	out := make([]Tier, 0, len(ladder))
	for _, tier := range ladder {
		if !localTiers[tier] {
			tier = TierLocalSmall
			if hasLarge {
				tier = TierLocalLarge
			}
		}
		if len(out) == 0 || out[len(out)-1] != tier {
			out = append(out, tier)
		}
	}
	return out
}

// ServesTier reports whether the task accepts a call pinned to tier and keeps it
// on that tier's own binding.
func (cfg RoutingConfig) ServesTier(task Task, tier Tier) bool {
	_, hasLarge := cfg.Tiers[TierLocalLarge]
	return slices.Contains(cfg.Ladder(task), tier) && slices.Equal(profileLadder(cfg.Profile, hasLarge, []Tier{tier}), []Tier{tier})
}

type plannedBinding struct {
	tier       Tier
	config     ProviderConfig
	dimensions int
}

// The plan resolves the stored binding, whose lanes read their host and pins
// from its providers. A serving role can lag it until its next rebind;
// in-flight calls retain their original installed snapshot.
func boundPlan(cfg RoutingConfig, task Task, band string) ([]plannedBinding, bool) {
	cfg = cfg.PlanFor(task)
	if cfg.Embeddings.Dimensions == 0 {
		cfg.Embeddings.Dimensions = defaultEmbedDimensions
	}
	if task == TaskEmbeddings {
		if cfg.Embeddings.Provider == "" {
			return nil, false
		}
		return []plannedBinding{{tier: TierEmbedLane, config: cfg.Embeddings.ProviderConfig, dimensions: cfg.Embeddings.Dimensions}}, false
	}
	// Only the disposition matters in a preview; the response has its own reset clock.
	ladder, _, err := budgetLadder(task, cfg.Ladder(task), band, time.Time{})
	if err != nil {
		return nil, true
	}
	_, hasLarge := cfg.Tiers[TierLocalLarge]
	ladder = profileLadder(cfg.Profile, hasLarge, ladder)
	out := make([]plannedBinding, 0, len(ladder))
	for _, tier := range ladder {
		if binding, ok := cfg.Tiers[tier]; ok && binding.Provider != "" {
			out = append(out, plannedBinding{tier: tier, config: binding})
		}
	}
	return out, false
}

func sameBindings(a, b []plannedBinding) bool {
	return slices.EqualFunc(a, b, func(a, b plannedBinding) bool {
		return a.dimensions == b.dimensions && reflect.DeepEqual(a.config, b.config)
	})
}

func routeImpact(normal, effective []plannedBinding, blocked bool) string {
	if blocked {
		return "budget_blocked"
	}
	if len(effective) == 0 {
		return "unconfigured"
	}
	if sameBindings(normal, effective) {
		return "unchanged"
	}
	if len(normal) == 0 || !sameBindings(normal[:1], effective[:1]) {
		return "model_changed"
	}
	return "fallback_changed"
}

// withDecisionLeadChange folds a moved decision lead into a tier impact. Alone
// it is decision_changed; beside a moved fallback both the first answer and a
// later one changed, which is what model_changed already says; a moved lead
// tier, a budget block or no ladder at all is the bigger fact and stands.
func withDecisionLeadChange(tierImpact string) string {
	switch tierImpact {
	case "unchanged":
		return "decision_changed"
	case "fallback_changed":
		return "model_changed"
	default:
		return tierImpact
	}
}

func wireCandidates(plan []plannedBinding) []aiapi.AiRouteCandidate {
	out := make([]aiapi.AiRouteCandidate, 0, len(plan))
	for _, binding := range plan {
		// A vendor's default spelled out dials its public cloud exactly as an
		// empty host does, so it is not an endpoint the operator configured.
		processing := "configured_endpoint"
		if providerIsVendorHosted(binding.config.Provider) && sameHost(binding.config.Provider, binding.config.BaseURL, "") {
			processing = "cloud_provider"
		}
		out = append(out, aiapi.AiRouteCandidate{Tier: string(binding.tier), Provider: binding.config.Provider, Model: binding.config.Model, Processing: processing})
	}
	return out
}

// withCertification stamps each candidate with the verdict CertificationFor
// gives the model it names for task. A model that is not measured keeps no stamp.
func withCertification(candidates []aiapi.AiRouteCandidate, plan []plannedBinding, task Task, profile Profile) {
	for i, binding := range plan {
		candidates[i].Certification = certificationWire(CertificationFor(task, binding.config, profile))
	}
}

func certificationWire(cert Certification) *aiapi.AiRouteCertification {
	if cert.Verdict == "" {
		return nil
	}
	return &aiapi.AiRouteCertification{Verdict: cert.Verdict, Current: !cert.RecheckPending}
}

// switchedCertification grades the model a provider answered with in place of
// the one bound on tier. It keeps the binding's own settings, so the served
// model is looked up the way a bound model with those settings would be. Nil
// when no record measures it, or when cfg no longer walks tier for task.
func switchedCertification(cfg RoutingConfig, task Task, tier Tier, served string) *aiapi.AiRouteCertification {
	plan, _ := boundPlan(cfg, task, BandNormal)
	for _, binding := range plan {
		if binding.tier == tier {
			switched := binding.config
			switched.Model = served
			return certificationWire(CertificationFor(task, switched, cfg.Profile))
		}
	}
	return nil
}

// leadingTierOf is the rung task is first sent to under cfg, read through the
// ladder the router walks.
func leadingTierOf(cfg RoutingConfig, task Task) Tier {
	if ladder := cfg.PlanFor(task).Ladder(task); len(ladder) > 0 {
		return ladder[0]
	}
	return ""
}

// FeatureRoutes describes policy selection, not a promise that a provider will answer.
func FeatureRoutes(normalConfig, effectiveConfig RoutingConfig, band string) []aiapi.AiFeatureRoute {
	return compareFeatureRoutes(normalConfig, effectiveConfig, BandNormal, band)
}

func compareFeatureRoutes(normalConfig, effectiveConfig RoutingConfig, normalBand, band string) []aiapi.AiFeatureRoute {
	out := make([]aiapi.AiFeatureRoute, 0)
	tasks := append(RoutedTasks(), TaskEmbeddings)
	for _, task := range tasks {
		if task != TaskEmbeddings && Status(task) != StatusShipped {
			continue
		}
		normal, normalBlocked := boundPlan(normalConfig, task, normalBand)
		effective, blocked := boundPlan(effectiveConfig, task, band)
		name, summary := taskLabel(task)
		mode := string(taskExecutionModes[task])
		leading := string(leadingTierOf(effectiveConfig, task))
		if task == TaskEmbeddings {
			mode = "embedding"
			leading = "embeddings"
		}
		row := aiapi.AiFeatureRoute{
			Task: string(task), DisplayName: name, Summary: &summary, ExecutionMode: mode, LeadingTier: leading,
			NormalCandidates: wireCandidates(normal), EffectiveCandidates: wireCandidates(effective),
			Impact: routeImpact(normal, effective, blocked), BudgetExempt: task == TaskEmbeddings,
		}
		if task != TaskEmbeddings {
			degrades := DegradesOnOutage(task)
			row.DegradesOnOutage = &degrades
			decides, defaults := TaskDecides(task), TaskDefaults(task, plannedModels(effective))
			row.Decides = &decides
			row.Defaults = &aiapi.AiTaskSettings{
				DecisionTimeoutMs: int(defaults.DecisionTimeout.Milliseconds()), AttemptTimeoutMs: int(defaults.AttemptTimeout.Milliseconds()),
			}
			row.Certification = leadCertification(task, effective, effectiveConfig.Profile)
		}
		withCertification(row.NormalCandidates, normal, task, normalConfig.Profile)
		withCertification(row.EffectiveCandidates, effective, task, effectiveConfig.Profile)
		decisionRoute(&row, effectiveConfig, task, blocked)
		if decisionLeadChanged(normalConfig, effectiveConfig, task, normalBlocked, row) {
			row.Impact = withDecisionLeadChange(row.Impact)
		}
		out = append(out, row)
	}
	return out
}

func unusedTiers(cfg RoutingConfig) []string {
	used := map[string]bool{}
	for _, band := range []string{BandNormal, BandDegraded, BandQueued} {
		for _, row := range FeatureRoutes(cfg, cfg, band) {
			for _, ref := range row.EffectiveCandidates {
				used[ref.Tier] = true
			}
		}
	}
	out := make([]string, 0)
	for tier := range cfg.Tiers {
		if !used[string(tier)] {
			out = append(out, string(tier))
		}
	}
	slices.Sort(out)
	return out
}

// DegradesOnOutage says the task answers from the record's own facts once no
// model can, rather than failing: what ai-tasks.yaml declares as on_outage.
func DegradesOnOutage(task Task) bool { return taskDegradesOnOutage[task] }

// plannedModels is the provider and model each planned rung reaches.
func plannedModels(plan []plannedBinding) []boundModel {
	out := make([]boundModel, 0, len(plan))
	for _, rung := range plan {
		out = append(out, boundModel{provider: rung.config.Provider, model: rung.config.Model, thinking: rung.config.ThinkingLevel})
	}
	return out
}

// leadCertification grades the model that answers task first in plan: the
// effective lead, which the screen prints beside the grade.
func leadCertification(task Task, plan []plannedBinding, profile Profile) *aiapi.AiTaskCertification {
	if len(plan) == 0 {
		return nil
	}
	lead := plan[0].config
	cert := CertificationFor(task, lead, profile)
	return &aiapi.AiTaskCertification{Grade: cert.Grade, Model: lead.Model, RecheckPending: cert.RecheckPending}
}
