// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package ai

import (
	"fmt"
	"log/slog"
	"strings"
)

// DecisionCertKey is what a decision binding is certified FOR: one site of one
// task, on one provider and model. The runtime can see exactly these four, so
// the table keys on nothing else.
type DecisionCertKey struct {
	Task     Task
	Site     string
	Provider string
	Model    string
}

// DecisionCert is the stamp a certified row was recorded under: the decision
// scenario stamp and the corpus it was measured on.
type DecisionCert struct {
	PromptVersion string
	CorpusVersion string
}

// DecisionMinKept is the fewest kept answers a certified decision record needs
// to earn a row. Zero wrong in 15 kept bounds the wrong rate under 14% at 90%
// confidence (1 - 0.1^(1/15)); one kept answer bounded nothing.
const DecisionMinKept = 15

// UncertifiedDecisionSites names each decision site, as task/site, asked on
// tier whose lane's provider and model hold no certified row in the generated
// table (decisioncert_gen.go). The lane answers those sites all the same: a row
// is the operator's evidence for the binding, never a gate on it.
func (cfg RoutingConfig) UncertifiedDecisionSites(tier DecisionTier) []string {
	lane := cfg.DecisionsOn(tier)
	if lane == nil {
		return nil
	}
	var sites []string
	for _, task := range DecisionTasks() {
		if cfg.DecisionTierOf(task) != tier {
			continue
		}
		for _, site := range SitesFor(task) {
			key := DecisionCertKey{Task: task, Site: site.Name, Provider: lane.Provider, Model: lane.Model}
			if _, certified := decisionCertified[key]; !certified {
				sites = append(sites, string(task)+"/"+site.Name)
			}
		}
	}
	return sites
}

// logUncertifiedDecisionSites warns, at boot and at save, where a decision
// lane answers with no certified record behind it.
func logUncertifiedDecisionSites(log *slog.Logger, cfg RoutingConfig) {
	for _, tier := range DecisionTiers() {
		sites := cfg.UncertifiedDecisionSites(tier)
		if len(sites) == 0 {
			continue
		}
		lane := cfg.DecisionsOn(tier)
		log.Warn(fmt.Sprintf("ai: routing: a decision lane is bound to a model with no current certified record for these sites "+
			"(certified on at least %d kept answers, not stale); it answers them all the same", DecisionMinKept),
			"decision_tier", string(tier), "provider", lane.Provider, "model", lane.Model, "sites", strings.Join(sites, ","))
	}
}
