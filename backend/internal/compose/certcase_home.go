// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/aitasks"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	"github.com/margince/margince/backend/internal/compose/sellerday"
	"github.com/margince/margince/backend/internal/modules/agents/runner"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

type homeCases struct{ comparison bool }

// homeExpectation is what a right review of one moment looks like. First is
// the fact that must lead, or "" for a day with nothing urgent. Require names
// the actions a fact may take; Forbid names the actions it must never take.
//
// A busy day states one matter in several facts. FirstAny lists every fact that
// may lead in place of First. OneOf needs its action on at least one of its
// facts, and Once allows act on at most one.
type homeExpectation struct {
	First    string              `json:"first"`
	FirstAny []string            `json:"first_any,omitempty"`
	Require  map[string][]string `json:"require,omitempty"`
	Forbid   map[string][]string `json:"forbid,omitempty"`
	OneOf    []homeMatter        `json:"one_of,omitempty"`
	Once     [][]string          `json:"once,omitempty"`
}

type homeMatter struct {
	Facts   []string `json:"facts"`
	Actions []string `json:"actions"`
}

func (homeCases) Site() aitasks.Site {
	return aitasks.Site{Task: ai.TaskHomeReview, Variant: homeReviewSpec().Name, Kind: ai.SiteKindAgentLoop}
}

// Prepare builds the review the scheduler would send. A fixture with prior is
// an incremental update. The earlier order reaches the model as PriorOrder, as
// a later slot of the same day sends it. Dismissed holds the reader's "Not
// right" answers by deal fact: the one memory that outlives the day.
//
//nolint:ireturn // The certification harness runs each site through PreparedCase.
func (cases homeCases) Prepare(fixture, expected json.RawMessage) (aitasks.PreparedCase, error) {
	var f struct {
		Clock     time.Time             `json:"clock"`
		Facts     []homereview.Fact     `json:"facts"`
		Prior     []string              `json:"prior"`
		Dismissed map[string]string     `json:"dismissed"`
		Tools     []agentLoopToolAnswer `json:"tools"`
	}
	if json.Unmarshal(fixture, &f) != nil || f.Clock.IsZero() || len(f.Facts) == 0 {
		return nil, errors.New("supply a clock and facts")
	}
	var want homeExpectation
	dec := json.NewDecoder(bytes.NewReader(expected))
	dec.DisallowUnknownFields()
	if dec.Decode(&want) != nil {
		return nil, errors.New("supply the expected first fact, with optional require and forbid actions per fact")
	}
	known := make(map[string]bool, len(f.Facts))
	for _, fact := range f.Facts {
		known[fact.ID] = true
	}
	actions, err := runner.HomeReviewActions()
	if err != nil {
		return nil, err
	}
	if err := want.reachable(known, actions, f.Prior); err != nil {
		return nil, err
	}
	if err := dismiss(f.Facts, f.Dismissed); err != nil {
		return nil, err
	}
	in := homereview.Input{Reader: "seller", Day: f.Clock.Format(time.DateOnly), Revision: "fixture", Facts: f.Facts, Check: func(ctx context.Context) error { return ctx.Err() }}
	if !cases.comparison && len(f.Prior) > 0 {
		in.Prior = &homereview.Result{Reader: in.Reader, Day: in.Day, Revision: "prior"}
		for _, id := range f.Prior {
			in.Prior.Decisions = append(in.Prior.Decisions, homereview.Decision{ID: id})
		}
	}
	review, err := homereview.Prepare(in, f.Clock)
	if err != nil {
		return nil, err
	}
	prepared := &agentLoopCase{job: homeJob(review, "en"), tools: agentLoopToolSurface{answers: f.Tools}, home: want}
	if cases.comparison {
		return &comparisonCase{prepared: prepared}, nil
	}
	return &homeLoopCase{prepared}, nil
}

// dismiss appends each answer as the scheduler's fact reader does.
func dismiss(facts []homereview.Fact, answers map[string]string) error {
	for id, reason := range answers {
		at := slices.IndexFunc(facts, func(f homereview.Fact) bool { return f.ID == id })
		if at < 0 || facts[at].Kind != string(recordTypeDeal) {
			return fmt.Errorf("dismissed names %q, which is not a deal fact", id)
		}
		if !dealstatus.ValidNotRightReason(reason) {
			return fmt.Errorf("%s: %q is not a Not right reason", id, reason)
		}
		facts[at].Summary += sellerday.DismissedNote(reason)
	}
	return nil
}

// reachable refuses an expectation naming a fact the fixture lacks or an action
// outside the final schema. It also refuses one action both required and forbidden.
func (e homeExpectation) reachable(known map[string]bool, vocabulary, prior []string) error {
	if e.First != "" && !known[e.First] {
		return fmt.Errorf("first names %q, which is not a fact", e.First)
	}
	if e.First != "" && len(e.FirstAny) > 0 {
		return errors.New("name the first fact in first or in first_any, not in both")
	}
	if err := e.mattersReachable(known, vocabulary); err != nil {
		return err
	}
	for _, id := range prior {
		if !known[id] {
			return fmt.Errorf("prior names %q, which is not a fact", id)
		}
	}
	for _, rule := range []map[string][]string{e.Require, e.Forbid} {
		for id, named := range rule {
			if !known[id] {
				return fmt.Errorf("an action rule names %q, which is not a fact", id)
			}
			for _, action := range named {
				if !slices.Contains(vocabulary, action) {
					return fmt.Errorf("%s: %q is not a Home action", id, action)
				}
				if slices.Contains(e.Require[id], action) && slices.Contains(e.Forbid[id], action) {
					return fmt.Errorf("%s: %q is both required and forbidden", id, action)
				}
			}
		}
	}
	return nil
}

// gradeHome holds a completed run to the product's own acceptance first. A
// refused reply, or one leaving work unassessed, is invalid. An accepted reply
// that ranks or acts wrongly is a wrong answer, and the detail names every rule
// it broke.
func (c *agentLoopCase) gradeHome(res runner.Result) aitasks.Outcome {
	answer, err := c.job.Home.Accept(res.Final)
	if err != nil {
		return aitasks.Outcome{Result: aitasks.OutcomeInvalid, Detail: "the validator refused the review: " + err.Error()}
	}
	if left := c.job.Home.LeftOut(answer); len(left) > 0 {
		return aitasks.Outcome{Result: aitasks.OutcomeInvalid, Detail: "facts left unassessed, so it would not publish: " + strings.Join(left, ", ")}
	}
	if broken := c.home.broken(answer); len(broken) > 0 {
		return aitasks.Outcome{Result: aitasks.OutcomeWrongAnswer, Detail: strings.Join(broken, "; ")}
	}
	return aitasks.Outcome{Result: aitasks.OutcomeAccepted, Detail: "first action and every action rule verified"}
}

func (e homeExpectation) mattersReachable(known map[string]bool, vocabulary []string) error {
	named := slices.Concat(e.FirstAny, slices.Concat(e.Once...))
	for _, matter := range e.OneOf {
		if len(matter.Facts) == 0 || len(matter.Actions) == 0 {
			return errors.New("one_of needs facts and actions")
		}
		named = append(named, matter.Facts...)
		for _, action := range matter.Actions {
			if !slices.Contains(vocabulary, action) {
				return fmt.Errorf("one_of: %q is not a Home action", action)
			}
		}
	}
	for _, id := range named {
		if !known[id] {
			return fmt.Errorf("the answer names %q, which is not a fact", id)
		}
	}
	return nil
}

// brokenMatters holds the rules about a matter that stands in several facts.
func (e homeExpectation) brokenMatters(actions map[string]string) []string {
	var broken []string
	for _, matter := range e.OneOf {
		if !slices.ContainsFunc(matter.Facts, func(id string) bool { return slices.Contains(matter.Actions, actions[id]) }) {
			broken = append(broken, fmt.Sprintf("none of %s is %s", strings.Join(matter.Facts, ", "), strings.Join(matter.Actions, "|")))
		}
	}
	for _, facts := range e.Once {
		pushed := slices.DeleteFunc(slices.Clone(facts), func(id string) bool { return actions[id] != "act" })
		if len(pushed) > 1 {
			broken = append(broken, "one matter is act more than once: "+strings.Join(pushed, ", "))
		}
	}
	return broken
}

func (e homeExpectation) broken(answer homereview.Result) []string {
	var broken []string
	leads := e.FirstAny
	if len(leads) == 0 {
		leads = []string{e.First}
	}
	if !slices.Contains(leads, answer.First) {
		broken = append(broken, fmt.Sprintf("first is %s, want %s", factOrNothing(answer.First), factOrNothing(strings.Join(leads, " or "))))
	}
	actions := make(map[string]string, len(answer.Decisions))
	for _, d := range answer.Decisions {
		actions[d.ID] = d.Action
	}
	for _, id := range slices.Sorted(maps.Keys(e.Require)) {
		if got := actions[id]; !slices.Contains(e.Require[id], got) {
			broken = append(broken, fmt.Sprintf("%s is %s, want one of %s", id, factOrNothing(got), strings.Join(e.Require[id], "|")))
		}
	}
	for _, id := range slices.Sorted(maps.Keys(e.Forbid)) {
		if got := actions[id]; slices.Contains(e.Forbid[id], got) {
			broken = append(broken, fmt.Sprintf("%s is %s, which it must never be", id, got))
		}
	}
	return append(broken, e.brokenMatters(actions)...)
}

func factOrNothing(value string) string {
	if value == "" {
		return "nothing"
	}
	return value
}

type comparisonCase struct{ prepared *agentLoopCase }

func (c *comparisonCase) Run(ctx context.Context, client aitasks.Completer) (aitasks.Trace, error) {
	review := c.prepared.job.Home
	request := sellerday.CandidateRequest(sellerday.TrialPrompt{
		Language: "en", Evidence: review.Evidence, HasLeads: review.HasLeads(),
		Subjects: model.AboutNoContact("fictional Home case"),
	})
	reply, err := client.Complete(ctx, request)
	return aitasks.Trace{Requests: []model.Request{request}, Output: reply.Text}, err
}

func (c *comparisonCase) Evaluate(trace aitasks.Trace) aitasks.Outcome {
	return c.prepared.gradeHome(runner.Result{Final: sellerday.CandidateAnswer(trace.Output)})
}
