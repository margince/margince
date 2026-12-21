// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"fmt"
	"maps"
	"slices"
)

// DecisionTier names the decision lane a decision task starts on. Default is
// `decisions:`; Premium is `premium_decisions:`, a stronger model a task picks.
type DecisionTier string

// The two decision tiers, spelled as the routing setting and the contract store them.
const (
	DecisionTierDefault DecisionTier = "default"
	DecisionTierPremium DecisionTier = "premium"
)

// DecisionTiers lists the tiers in the order the screen shows them.
func DecisionTiers() []DecisionTier { return []DecisionTier{DecisionTierDefault, DecisionTierPremium} }

// TaskDecisionTier is the tier the task contract starts task on.
func TaskDecisionTier(task Task) DecisionTier {
	if tier, ok := taskDecisionTiers[task]; ok {
		return tier
	}
	return DecisionTierDefault
}

// DecisionTierOf is the tier task starts on under cfg: the operator's choice
// in task_decisions, else the contract's.
func (cfg RoutingConfig) DecisionTierOf(task Task) DecisionTier {
	if tier, ok := cfg.TaskDecisions[task]; ok {
		return tier
	}
	return TaskDecisionTier(task)
}

// DecisionsOn is the lane bound on tier, nil when it binds none.
func (cfg RoutingConfig) DecisionsOn(tier DecisionTier) *DecisionsConfig {
	if tier == DecisionTierPremium {
		return cfg.PremiumDecisions
	}
	return cfg.Decisions
}

// WithDecisionsOn is cfg with lane bound on tier.
func (cfg RoutingConfig) WithDecisionsOn(tier DecisionTier, lane *DecisionsConfig) RoutingConfig {
	if tier == DecisionTierPremium {
		cfg.PremiumDecisions = lane
	} else {
		cfg.Decisions = lane
	}
	return cfg
}

// DecisionsFor is the lane task is asked on, nil when its tier binds none.
func (cfg RoutingConfig) DecisionsFor(task Task) *DecisionsConfig {
	return cfg.DecisionsOn(cfg.DecisionTierOf(task))
}

// decisionLaneTier is the tier stamped on a decision call, so each lane's
// calls stay on its own sheet.
func decisionLaneTier(tier DecisionTier) Tier {
	if tier == DecisionTierPremium {
		return TierDecidePremiumLane
	}
	return TierDecideLane
}

// withoutStaleTaskDecisions drops a stored tier for a known task that no
// longer decides, so an upgrade cannot invalidate the binding. It also drops
// a tier equal to the contract's, so choosing it again does not pin it there.
func (cfg RoutingConfig) withoutStaleTaskDecisions() RoutingConfig {
	if len(cfg.TaskDecisions) == 0 {
		return cfg
	}
	kept := maps.Clone(cfg.TaskDecisions)
	maps.DeleteFunc(kept, func(task Task, tier DecisionTier) bool {
		known := slices.Contains(retiredTasks, task) || slices.Contains(AllTasks(), task)
		return known && (!TaskDecides(task) || tier == TaskDecisionTier(task))
	})
	if len(kept) == 0 {
		kept = nil
	}
	cfg.TaskDecisions = kept
	return cfg
}

func (cfg RoutingConfig) validateTaskDecisions() error {
	for _, task := range slices.Sorted(maps.Keys(cfg.TaskDecisions)) {
		if !TaskDecides(task) {
			return fmt.Errorf("ai: routing config: task_decisions names %q, which asks no decision questions", task)
		}
		if tier := cfg.TaskDecisions[task]; !slices.Contains(DecisionTiers(), tier) {
			return fmt.Errorf("ai: routing config: task_decisions.%s is %q; use %v", task, tier, DecisionTiers())
		}
	}
	return nil
}
