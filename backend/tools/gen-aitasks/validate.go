// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

// What the contract must say before anything is generated from it.
//
// Its own file because the refusals are the product here: each one names a
// declaration that would otherwise compile into a binary and be discovered by
// a contact instead — an unknown tier, a mode paired with the wrong budget
// posture, a task nobody can name.

import (
	"errors"
	"fmt"
	"strings"
)

// validate enforces the contract's own invariants. Every tier a ladder or
// degrade_to entry names must be declared in tiers. Every task name is a valid
// Go-identifier source. The execution mode is one of the two the runtime
// understands, and it alone decides what a spent budget does.
// Status and sites are a closed pair too: a shipped task owes at least one
// uniquely named site of a known kind, a planned task owes none. A declared
// company-context policy must be internally coherent.
func (c contract) validate() error {
	if len(c.Tiers) == 0 {
		return errors.New("contract declares no tiers")
	}
	tierSet := make(map[string]bool, len(c.Tiers))
	for _, t := range c.Tiers {
		tierSet[t] = true
	}
	if len(c.Tasks) == 0 {
		return errors.New("contract declares no tasks")
	}
	for name, def := range c.Tasks {
		if err := validateTask(name, def, tierSet); err != nil {
			return err
		}
	}
	for from, to := range c.DegradeTo {
		if !tierSet[from] {
			return fmt.Errorf("degrade_to: unknown tier %q", from)
		}
		if !tierSet[to] {
			return fmt.Errorf("degrade_to: tier %q degrades to unknown tier %q", from, to)
		}
	}
	return nil
}

// validateTask refuses one task's declaration.
//
// Split from validate for the length ceiling, and it reads better for it:
// the outer function is about the contract as a whole — its tiers, its
// degrade ladder — and this one is entirely about a single task's fields.
func validateTask(name string, def taskDef, tierSet map[string]bool) error {
	if !taskNameRE.MatchString(name) {
		return fmt.Errorf("task %q: name must match %s", name, taskNameRE.String())
	}
	if err := checkDisplayName(name, def.DisplayName); err != nil {
		return err
	}
	if err := checkSummary(name, def.Summary); err != nil {
		return err
	}
	if len(def.Ladder) == 0 {
		return fmt.Errorf("task %q: ladder is empty", name)
	}
	for _, tier := range def.Ladder {
		if !tierSet[tier] {
			return fmt.Errorf("task %q: ladder names unknown tier %q", name, tier)
		}
	}
	switch def.ExecutionMode {
	case "interactive", "background":
	default:
		return fmt.Errorf("task %q: execution_mode must be \"interactive\" or \"background\", got %q", name, def.ExecutionMode)
	}
	switch def.OnOutage {
	case "":
	case "degrades":
		if def.ExecutionMode != "interactive" {
			return fmt.Errorf("task %q: on_outage degrades needs execution_mode interactive — a background task waits for its provider and has no answer to degrade to", name)
		}
	default:
		return fmt.Errorf("task %q: on_outage must be \"degrades\" or absent, got %q", name, def.OnOutage)
	}
	switch def.Status {
	case statusShipped:
		if len(def.Sites) == 0 {
			return fmt.Errorf("task %q: status shipped requires at least one site — a shipped task with no site cannot be certified, and would present as covered", name)
		}
	case statusPlanned:
		if len(def.Sites) > 0 {
			return fmt.Errorf("task %q: status planned declares %d site(s); a planned task has no implementation", name, len(def.Sites))
		}
	default:
		return fmt.Errorf("task %q: status must be %q or %q, got %q", name, statusShipped, statusPlanned, def.Status)
	}
	seenSite := make(map[string]bool, len(def.Sites))
	for _, s := range def.Sites {
		if !siteNameRE.MatchString(s.Name) {
			return fmt.Errorf("task %q: site name %q must match %s", name, s.Name, siteNameRE.String())
		}
		if seenSite[s.Name] {
			return fmt.Errorf("task %q: site %q is declared twice", name, s.Name)
		}
		seenSite[s.Name] = true
		if !siteKinds[s.Kind] {
			return fmt.Errorf("task %q: site %q has unknown kind %q", name, s.Name, s.Kind)
		}
		if s.Overridable && s.Kind != kindOneShot {
			return fmt.Errorf("task %q: site %q is overridable but is %s; only a one_shot site sends the one system text an override changes", name, s.Name, s.Kind)
		}
		if s.Overridable && def.Decision {
			return fmt.Errorf("task %q: site %q is overridable but the task asks a decision model first, which no override reaches, so the site would answer from two prompts", name, s.Name)
		}
	}
	if err := validateSiteTools(name, def); err != nil {
		return err
	}
	if err := validateDecision(name, def); err != nil {
		return err
	}
	if def.LatencyScalesWithInput && def.ExecutionMode != "interactive" {
		return fmt.Errorf("task %q: latency_scales_with_input applies only to an interactive task, "+
			"the only kind held to a time limit from certified latency", name)
	}
	if err := validateSubjectRestriction(name, def); err != nil {
		return err
	}
	return def.CompanyContext.validate(name)
}

// validateSubjectRestriction holds the restriction posture: honour, or none
// with the reason the task reads no contact's data.
func validateSubjectRestriction(name string, def taskDef) error {
	switch {
	case def.SubjectRestriction == restrictionHonour && def.SubjectRestrictionReason == "":
		return nil
	case def.SubjectRestriction == restrictionHonour:
		return fmt.Errorf("task %q: subject_restriction honour takes no subject_restriction_reason", name)
	case def.SubjectRestriction == restrictionNone && strings.TrimSpace(def.SubjectRestrictionReason) == "":
		return fmt.Errorf("task %q: subject_restriction none needs a subject_restriction_reason saying why it reads no contact's data", name)
	case def.SubjectRestriction == restrictionNone:
		return nil
	}
	return fmt.Errorf("task %q: subject_restriction must be %q or %q, got %q", name, restrictionHonour, restrictionNone, def.SubjectRestriction)
}

// The two restriction postures a task declares.
const (
	restrictionHonour = "honour"
	restrictionNone   = "none"
)

// validateDecision refuses a decision form on a task that cannot carry one.
// A decision attempt is a network call ahead of the ladder, and only a
// background task's deadline has room for it; a planned task has no site for
// an adapter to build the decision request at.
func validateDecision(name string, def taskDef) error {
	if def.Decision && (def.Status != statusShipped || def.ExecutionMode != "background") {
		return fmt.Errorf("task %q: decision: true needs status shipped and execution_mode background — "+
			"a decision attempt is a further network call that an interactive route deadline does not budget for, "+
			"and a planned task has no site to adapt", name)
	}
	switch def.DecisionTier {
	case "", "premium":
	default:
		return fmt.Errorf("task %q: decision_tier %q is no decision tier; name premium, or leave it out for default", name, def.DecisionTier)
	}
	if def.DecisionTier != "" && !def.Decision {
		return fmt.Errorf("task %q: decision_tier needs decision: true, since a task with no decision form is never asked one", name)
	}
	return nil
}
