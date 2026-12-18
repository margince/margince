// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

// A new activity may wake one deal. Losing an earlier source invalidates the whole proof.
func dealScope(subjects model.Subjects, previous map[string]bool) string {
	if previous != nil {
		subjects.Activities = slices.DeleteFunc(slices.Clone(subjects.Activities), func(id ids.UUID) bool {
			return !previous[id.String()]
		})
	}
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%#v", subjects)))
}

var relativeTime = regexp.MustCompile(`(?i)\b(today|tomorrow|tonight|yesterday|hours?|minutes?|(this|next|last) (morning|afternoon|evening|week|month)|monday|tuesday|wednesday|thursday|friday|saturday|sunday|days? ago)\b`)

func (r *Review) priorBriefs() map[string]Decision {
	in := r.input
	if in.Partial || in.Subjects == nil || len(in.QuietDeals) == 0 || in.Policy == "" {
		return nil
	}
	r.dealScope = dealScope(*in.Subjects, nil)
	r.dealEvidence = make(map[string]string, len(in.QuietDeals))
	if !r.canReuseBriefs() {
		return nil
	}
	prior := make(map[string]Decision)
	for _, d := range in.Prior.Decisions {
		if d.Action == routineAction && d.Review == "" && d.Evidence != "" && d.Why != "" && !relativeTime.MatchString(d.Why) {
			prior[d.ID] = d
		}
	}
	return prior
}

func (r *Review) canReuseBriefs() bool {
	in, p := r.input, r.input.Prior
	return p != nil && p.Reader == in.Reader && p.Day == in.Day && !p.Partial && !p.UsedTools && len(p.Reads) == 0 && len(p.Unassessed) == 0 &&
		p.ActivitySources != nil && !p.At.After(r.now) && p.Next.After(r.now) && p.DealScope != "" && p.DealScope == dealScope(*in.Subjects, p.ActivitySources)
}

func (r *Review) reuseDeal(f Fact, prior map[string]Decision, shared map[string]bool) bool {
	owner := r.input.QuietDeals[f.ID]
	if owner == "" || r.dealEvidence == nil || f.needsReview() ||
		shared[f.Record] || shared[f.Thread] {
		return false
	}
	for _, e := range f.Entries {
		if e.Open || shared[e.Record] {
			return false
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%q/%#v", r.input.Policy, r.input.Language, owner, f)))
	r.dealEvidence[f.ID] = digest
	d, ok := prior[f.ID]
	if !ok || r.input.Prior.DealEvidence[f.ID] != digest || !r.input.Prior.ActivitySources[d.Evidence] ||
		!slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Record == d.Evidence }) {
		return false
	}
	r.reused = append(r.reused, d)
	return true
}

// A task, lead or another deal may change the meaning of an otherwise identical conversation.
func sharedSources(facts []Fact) map[string]bool {
	first := make(map[string]string)
	shared := make(map[string]bool)
	for _, f := range facts {
		visit := func(id string) {
			if id == "" {
				return
			}
			if prev, seen := first[id]; seen && prev != f.ID {
				shared[id] = true
			}
			first[id] = f.ID
		}
		visit(f.Record)
		visit(f.SourceActivity)
		visit(f.Thread)
		for _, e := range f.Entries {
			visit(e.Record)
		}
	}
	return shared
}

func (f Fact) needsReview() bool {
	return f.Obligation || f.Due != "" || f.Recipient != "" || f.WaitingUntil != ""
}
