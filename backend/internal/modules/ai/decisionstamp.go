// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"errors"
	"reflect"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
)

func decisionSkipFor(lane *DecisionsConfig) string {
	if lane == nil {
		return DecisionSkipUnbound
	}
	return ""
}

func decisionRoute(row *crmcontracts.AiFeatureRoute, cfg RoutingConfig, task Task, blocked bool) {
	if !TaskDecides(task) {
		return
	}
	tier := cfg.DecisionTierOf(task)
	row.DecisionTier = (*string)(&tier)
	skip := decisionSkipFor(cfg.DecisionsOn(tier))
	if task == TaskMailAssessment {
		var problem mailBindingError
		if _, err := cfg.mailPlanOrReason(); errors.As(err, &problem) {
			skip = problem.skip
		}
	}
	// The lane reads its host from its provider, as every planned lane does.
	if lane := cfg.canonical().resolveProviders().DecisionsOn(tier); lane != nil {
		row.DecisionCandidate = &crmcontracts.AiRouteCandidate{
			Tier: string(decisionLaneTier(tier)), Provider: lane.Provider, Model: lane.Model,
			Processing: decisionProcessing(*lane),
		}
	}
	if skip != "" {
		row.DecisionSkipReason = &skip
		return
	}
	// A deferred feature asks nothing at all, so the lane does not answer it
	// either; the row's impact already says why.
	row.DecisionFirst = !blocked
}

func decisionProcessing(lane DecisionsConfig) string {
	if lane.isLocal() {
		return "configured_endpoint"
	}
	return "cloud_provider"
}

// decisionLeadChanged reports whether the model that answers task FIRST moved
// between two routing documents on the decision lane alone: the lane started or
// stopped answering it, or answers it on another binding. after is the
// proposed document's row, already stamped. A lane that answers the feature in
// neither document changes nothing a caller sees, whatever its skip reason.
func decisionLeadChanged(before, proposed RoutingConfig, task Task, beforeBlocked bool, after crmcontracts.AiFeatureRoute) bool {
	var was crmcontracts.AiFeatureRoute
	decisionRoute(&was, before, task, beforeBlocked)
	if was.DecisionFirst != after.DecisionFirst {
		return true
	}
	return after.DecisionFirst && !reflect.DeepEqual(before.PlanFor(task).Decisions, proposed.PlanFor(task).Decisions)
}
