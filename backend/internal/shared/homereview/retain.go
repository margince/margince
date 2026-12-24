// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"encoding/json"
	"maps"
	"slices"

	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
)

// Retain never publishes a day made solely of placeholders. Recheck the
// merged answer, including pauses, before returning any surviving advice.
func (d *Draft) Retain(r *Review) (Result, bool) {
	if !d.Pending() {
		return Result{}, false
	}
	patch, pending := d.placeholders(r)
	if len(pending) != len(d.pending) {
		return Result{}, false
	}
	merged, err := d.merge(patch)
	if err != nil {
		return Result{}, false
	}
	safe := Draft{answer: merged}
	safe.alignFirst(r)
	raw, err := json.Marshal(safe.answer)
	if err != nil {
		return Result{}, false
	}
	out, err := r.Accept(raw)
	if err != nil || len(r.LeftOut(out)) != 0 || !slices.ContainsFunc(out.Decisions, func(row Decision) bool { return !pending[row.ID] && row.hasAdvice() }) {
		return Result{}, false
	}
	out.Partial = true
	for i, row := range out.Decisions {
		if pending[row.ID] {
			out.Decisions[i] = Decision{ID: row.ID, Action: row.Action, Review: row.Review, Why: langcopy.For(r.input.Language).Say(handoffWords.Unreviewed), PriorityOnly: true}
		}
	}
	// A generic check must never become a reusable deal brief or lead classification.
	out.DealEvidence = maps.Clone(out.DealEvidence)
	out.LeadEvidence = maps.Clone(out.LeadEvidence)
	for id := range pending {
		delete(out.DealEvidence, id)
		delete(out.LeadEvidence, id)
	}
	return out, r.input.CanPublish(out)
}

func (d *Draft) placeholders(r *Review) (homeAnswer, map[string]bool) {
	prior := map[string]bool{}
	if p := r.input.Prior; p != nil && p.Reader == r.input.Reader {
		for _, row := range p.Decisions {
			prior[row.ID] = row.priority()
		}
	}
	patch := homeAnswer{First: d.answer.First}
	pending := make(map[string]bool, len(d.pending))
	for _, f := range r.input.Facts {
		label, shown := r.ids.RefOf(f.ID)
		if _, bad := d.pending[label]; !shown || !bad {
			continue
		}
		pending[f.ID] = true
		row := modelDecision{ID: label, Action: routineAction, Why: langcopy.For(r.input.Language).Say(handoffWords.Unreviewed)}
		if f.WaitingUntil > r.input.Day && !f.dueDuringPause(r.now.Location()) {
			row.Action, row.Review = waitAction, f.WaitingUntil
		} else if f.Obligation || prior[f.ID] {
			row.Action = checkFirst
		}
		patch.Decisions = append(patch.Decisions, row)
	}
	return patch, pending
}
