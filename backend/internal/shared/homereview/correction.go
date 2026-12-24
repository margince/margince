// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type violation struct{ rule, hint string }

func (v violation) Error() string { return v.hint }

type homeAnswer struct {
	First     *string         `json:"first"`
	Decisions []modelDecision `json:"decisions"`
}

func decodeAnswer(raw json.RawMessage) (homeAnswer, error) {
	var answer homeAnswer
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) || dec.Decode(&answer) != nil || answer.First == nil || answer.Decisions == nil {
		return homeAnswer{}, violation{"format", "supply first and decisions in the Home format"}
	}
	return answer, nil
}

// Validation has no model text or record identifiers. A fact number is local to the prompt.
type Validation struct {
	Rule, Kind, Outcome                string
	FactNumber, Happened, Reason, Next int
}

func measure(rule string, f Fact, d Decision) Validation {
	number, err := strconv.Atoi(strings.TrimPrefix(d.ID, "f"))
	if err != nil {
		number = 0
	}
	return Validation{Rule: rule, Kind: f.Kind, FactNumber: number, Happened: utf8.RuneCountInString(d.Happened), Reason: utf8.RuneCountInString(d.Why), Next: utf8.RuneCountInString(d.NextStep)}
}

// Draft belongs to one run. Accepted decisions stay in memory, outside the correction prompt.
type Draft struct {
	answer  homeAnswer
	pending map[string]violation
	events  []Validation
}

// Pending means a reply can still be repaired by label.
func (d *Draft) Pending() bool { return len(d.pending) > 0 }

// Submit accepts a complete first answer, then only replacements for named labels.
func (d *Draft) Submit(r *Review, raw json.RawMessage) (json.RawMessage, error) {
	d.events = nil
	answer, err := decodeAnswer(raw)
	if err != nil {
		return nil, err
	}
	patch := d.Pending()
	if patch {
		answer, err = d.merge(answer)
		if err != nil {
			return nil, fmt.Errorf("%w. Outstanding: %s", err, d.feedback())
		}
	}
	if err = d.inspect(r, answer); err != nil {
		if !patch && d.allowedGap(r, raw) {
			return raw, nil
		}
		return nil, err
	}
	d.alignFirst(r)
	merged, err := json.Marshal(d.answer)
	if err != nil {
		return nil, err
	}
	result, err := r.Accept(merged)
	if err != nil {
		return nil, err
	}
	if len(r.LeftOut(result)) > 0 {
		return nil, violation{"missing", "supply the missing decisions"} //nolint:goconst // a constant moves the certified check hash
	}
	return merged, nil
}

// An omitted optional brief is already publishable alongside useful work.
// Never spend a correction or risk losing that work while fetching the brief.
func (d *Draft) allowedGap(r *Review, raw json.RawMessage) bool {
	if len(d.events) != 1 || d.events[0].Rule != "missing" {
		return false
	}
	result, err := r.Accept(raw)
	if err != nil || len(r.LeftOut(result)) != 1 || !r.input.CanPublish(result) {
		return false
	}
	d.events = nil
	return true
}

func (d *Draft) merge(patch homeAnswer) (homeAnswer, error) {
	invalid := violation{"patch_scope", "correct only the requested decisions, once each, keeping first unchanged"}
	if *patch.First != *d.answer.First && len(d.answer.Decisions) > 0 {
		return homeAnswer{}, invalid
	}
	replacements := make(map[string]modelDecision, len(patch.Decisions))
	for _, row := range patch.Decisions {
		if _, ok := d.pending[row.ID]; !ok {
			return homeAnswer{}, invalid
		}
		if _, dup := replacements[row.ID]; dup {
			return homeAnswer{}, invalid
		}
		replacements[row.ID] = row
	}
	if len(replacements) == 0 {
		return homeAnswer{}, invalid
	}
	out := homeAnswer{First: d.answer.First, Decisions: slices.Clone(d.answer.Decisions)}
	for i, row := range out.Decisions {
		if replacement, ok := replacements[row.ID]; ok {
			out.Decisions[i] = replacement
			delete(replacements, row.ID)
		}
	}
	for _, row := range patch.Decisions {
		if _, missing := replacements[row.ID]; missing {
			out.Decisions = append(out.Decisions, row)
		}
	}
	if len(d.answer.Decisions) == 0 {
		out.First = patch.First
	}
	return out, nil
}

func (d *Draft) inspect(r *Review, answer homeAnswer) error {
	if _, known := r.ids.ID(*answer.First); !known && *answer.First != "" {
		d.repaired(Validation{Rule: "unknown_first"})
		empty := ""
		answer.First = &empty
	}
	prior := d.pending
	d.answer = homeAnswer{First: answer.First, Decisions: make([]modelDecision, 0, len(answer.Decisions))}
	d.pending = make(map[string]violation)
	seen := map[string]bool{}
	names := r.input.roster()
	for _, row := range answer.Decisions {
		id, ok := r.ids.ID(row.ID)
		if !ok {
			d.repaired(Validation{Rule: "unknown_label"})
			continue
		}
		f := r.facts[id]
		if seen[id] {
			if _, bad := d.pending[row.ID]; !bad {
				d.reject(f, row.Decision, violation{"duplicate", "supply one decision for this label"})
			}
			continue
		}
		seen[id] = true
		d.answer.Decisions = append(d.answer.Decisions, row)
		_, requested := prior[row.ID]
		if prior != nil && !requested {
			continue
		}
		d.check(r, names, f, row)
		if _, bad := d.pending[row.ID]; requested && !bad {
			event := measure(prior[row.ID].rule, f, row.Decision)
			event.Outcome = "corrected"
			d.events = append(d.events, event)
		}
	}
	d.missing(r, seen)
	if d.Pending() {
		return errors.New(d.feedback())
	}
	return nil
}

func (d *Draft) missing(r *Review, seen map[string]bool) {
	for _, f := range r.input.Facts {
		label, shown := r.ids.RefOf(f.ID)
		if !shown || seen[f.ID] || f.asksNothing() {
			continue
		}
		missing := violation{"missing", "supply the missing decision"}
		if f.Obligation {
			missing.hint = "keep every personal obligation in decisions"
		}
		d.reject(f, Decision{ID: label}, missing)
	}
}

func (d *Draft) check(r *Review, names roster, f Fact, row modelDecision) {
	decision, err := r.evaluate(row, f, names)
	if err != nil {
		v, ok := errors.AsType[violation](err)
		if !ok {
			v = violation{"invalid", "supply a valid decision"}
		}
		d.reject(f, row.Decision, v)
		return
	}
	if decision.missingDealBrief(f, r.input.Day) {
		d.reject(f, row.Decision, violation{"deal_brief", "give this deal a brief"})
		return
	}
	if f.Kind == leadKind && utf8.RuneCountInString(row.LeadReason()) > longestReason {
		d.repaired(measure("lead_explanation_too_long", f, row.Decision))
	}
	if f.HistoryOnly && !row.explainsHistory() {
		d.repaired(measure("history_lead_incomplete", f, row.Decision))
	}
}

func (d *Draft) reject(f Fact, row Decision, v violation) {
	d.pending[row.ID] = v
	d.events = append(d.events, measure(v.rule, f, row))
}

func (d *Draft) repaired(event Validation) {
	event.Outcome = "repaired"
	d.events = append(d.events, event)
}

// Labels keeps the provider schema and the correction instructions in the same order.
func (d *Draft) Labels() []string { return slices.Sorted(maps.Keys(d.pending)) }

func (d *Draft) feedback() string {
	var hints []string
	for _, label := range d.Labels() {
		hints = append(hints, label+": "+d.pending[label].hint)
	}
	return strings.Join(hints, "; ")
}

// A repaired or missing row can become routine ahead of an urgent action.
// Promote the earliest eligible choice without reordering the other rows.
func (d *Draft) alignFirst(r *Review) {
	names := r.input.roster()
	rows := d.answer.Decisions
	lead, priority := -1, -1
	urgent := false
	for i, row := range rows {
		id, known := r.ids.ID(row.ID)
		if !known {
			return
		}
		decision, err := r.evaluate(row, r.facts[id], names)
		if err != nil {
			return
		}
		if lead < 0 && decision.Action != waitAction {
			lead = i
		}
		if priority < 0 && decision.priority() {
			priority = i
		}
		if decision.Action == actNow {
			urgent = true
			break
		}
	}
	first := ""
	moved := false
	if priority >= 0 && (urgent || *d.answer.First != "") {
		selected := rows[priority]
		first = selected.ID
		if priority != lead {
			moved = true
			copy(rows[lead+1:priority+1], rows[lead:priority])
			rows[lead] = selected
		}
	}
	if moved || *d.answer.First != first {
		d.answer.First = &first
		d.repaired(Validation{Rule: "first"})
	}
}

// Correction names only labels verified against this request. Refused prose
// may contain identifiers or instructions, so never feed it back.
func (d *Draft) Correction() string {
	first := ""
	if d.answer.First != nil {
		first = *d.answer.First
	}
	return fmt.Sprintf("Correction replaces the full-day output rule. Return final with first=%q and ONLY these decisions, once each. %s", first, d.feedback())
}

// Count bounds the output budget for a correction.
func (d *Draft) Count() int { return len(d.pending) }

// Events drains one call so a malformed next reply cannot repeat its measurements.
func (d *Draft) Events(err error, outcome string) []Validation {
	events := d.events
	d.events = nil
	rejected := false
	for i := range events {
		if events[i].Outcome == "" {
			events[i].Outcome = outcome
			rejected = true
		}
	}
	if err != nil && !rejected {
		rule := "format"
		if v, ok := errors.AsType[violation](err); ok {
			rule = v.rule
		}
		events = append(events, Validation{Rule: rule, Outcome: outcome})
	}
	return events
}

// HasAccepted distinguishes a small patch from a missing first answer.
func (d *Draft) HasAccepted() bool {
	return slices.ContainsFunc(d.answer.Decisions, func(row modelDecision) bool { _, bad := d.pending[row.ID]; return !bad })
}

// Unanswered links the failed provider turn to the checks that requested it.
func (d *Draft) Unanswered(r *Review) []Validation {
	var events []Validation
	for _, label := range d.Labels() {
		id, ok := r.ids.ID(label)
		if !ok {
			continue
		}
		event := measure(d.pending[label].rule, r.facts[id], Decision{ID: label})
		event.Outcome = "gave_up"
		events = append(events, event)
	}
	return events
}
