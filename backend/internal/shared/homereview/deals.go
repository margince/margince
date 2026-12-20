// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
)

var relativeTime = regexp.MustCompile(`(?i)\b(today|tomorrow|tonight|yesterday|hours?|minutes?|(this|next|last) (morning|afternoon|evening|week|month)|monday|tuesday|wednesday|thursday|friday|saturday|sunday|days? ago)\b`)

// Bind only complete, independent histories. A task on the same thread can
// change what a quiet deal means even when the deal itself did not change.
func (in Input) dealProofs() map[string]string {
	if in.Partial || in.Subjects == nil || len(in.QuietDeals) == 0 || in.Policy == "" {
		return nil
	}
	deals, activities := map[string]int{}, map[string]int{}
	for _, id := range in.Subjects.Deals {
		deals[id.String()]++
	}
	for _, id := range in.Subjects.Activities {
		activities[id.String()]++
	}
	uses := map[string]int{}
	for _, f := range in.Facts {
		for _, key := range f.sources() {
			uses[key]++
		}
	}
	proofs := make(map[string]string, len(in.QuietDeals))
	roster := in.RosterDigest()
	for _, f := range in.Facts {
		owner := in.QuietDeals[f.ID]
		if owner == "" || deals[f.Record] != 1 || !f.independentHistory(uses, activities) {
			continue
		}
		proofs[f.ID] = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%q/%q/%#v", in.Policy, in.Language, owner, roster, f)))
	}
	return proofs
}

func (f Fact) independentHistory(uses, activities map[string]int) bool {
	return f.Kind == dealKind && !f.Obligation && f.Due == "" && f.Recipient == "" && f.WaitingUntil == "" && f.SourceActivity == "" &&
		uses[f.Record] == 1 && (f.Thread == "" || uses[f.Thread] == 1) && len(f.Entries) > 0 &&
		!slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Open || uses[e.Record] != 1 || activities[e.Record] != 1 })
}

func (d Decision) reusableBrief() bool {
	return d.Action == routineAction && d.Review == "" && d.Why != "" && !relativeTime.MatchString(d.Why)
}

func (r *Review) canReuseBriefs() bool {
	p := r.input.Prior
	return len(r.dealEvidence) > 0 && p != nil && p.SourcesKnown() && p.Reader == r.input.Reader && p.Day == r.input.Day &&
		!p.Partial && !p.UsedTools && len(p.Reads) == 0 && len(p.Unassessed) == 0 && !p.At.After(r.now) && p.Next.After(r.now)
}

func (r *Review) priorBriefs() map[string]Decision {
	if !r.canReuseBriefs() {
		return nil
	}
	p := r.input.Prior
	prior := make(map[string]Decision)
	for _, d := range p.Decisions {
		if proof := r.dealEvidence[d.ID]; proof != "" && proof == p.DealEvidence[d.ID] && p.ActivitySources[d.Evidence] &&
			d.reusableBrief() {
			prior[d.ID] = d
		}
	}
	return prior
}
