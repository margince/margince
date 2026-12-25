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

func (f Fact) cites(record string) bool {
	return f.Kind == dealKind && slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Record == record })
}

func (r *Review) reusableBrief(f Fact, d Decision) bool {
	p := r.input.Prior
	if p.Day != r.input.Day || p.Partial || p.UsedTools || len(p.Unassessed) > 0 || !p.Next.After(r.now) {
		return false
	}
	if proof := r.dealEvidence[f.ID]; proof == "" || proof != p.DealEvidence[f.ID] || !p.ActivitySources[d.Evidence] {
		return false
	}
	return d.Action == routineAction && d.Review == "" && d.Why != "" && !relativeTime.MatchString(d.Why) && f.cites(d.Evidence)
}
