// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
)

var relativeTime = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(today|tomorrow|tonight|yesterday|hours?|minutes?|(this|next|last) (morning|afternoon|evening|week|month)|monday|tuesday|wednesday|thursday|friday|saturday|sunday|days? ago|heute|gestern|morgen|montag|dienstag|mittwoch|donnerstag|freitag|samstag|sonntag|hôm nay|hôm qua|ngày mai|tuần (này|sau|tới|trước)|thứ (hai|ba|tư|năm|sáu|bảy)|chủ nhật)(?:$|[^\p{L}])`)

// Only quiet histories can share evidence. A live task still needs joint ranking.
func (in Input) dealProofs(links map[string][]string) map[string]string {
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
		if in.QuietDeals[f.ID] != "" && !f.Obligation {
			continue
		}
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
		proofs[f.ID] = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%q/%q/%#v/%q", in.Policy, in.Language, owner, roster, f, links[f.ID])))
	}
	return proofs
}

func (f Fact) independentHistory(uses, activities map[string]int) bool {
	return f.Kind == dealKind && !f.Obligation && f.Due == "" && f.Recipient == "" && f.WaitingUntil == "" && f.SourceActivity == "" &&
		uses[f.Record] == 0 && (f.Thread == "" || uses[f.Thread] == 0) && len(f.Entries) > 0 &&
		!slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Open || uses[e.Record] != 0 || activities[e.Record] != 1 })
}

func (f Fact) cites(record string) bool {
	return f.Kind == dealKind && slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Record == record })
}

func (r *Review) reusableBrief(f Fact, d Decision) bool {
	p := r.input.Prior
	if !r.withinAdviceAge(d) || p.Partial || p.UsedTools || len(p.Unassessed) > 0 || (p.Day == r.input.Day && !p.Next.After(r.now)) {
		return false
	}
	if proof := r.dealEvidence[f.ID]; proof == "" || proof != p.DealEvidence[f.ID] || !p.ActivitySources[d.Evidence] {
		return false
	}
	if d.Why == "" || d.relative() || !f.cites(d.Evidence) {
		return false
	}
	return d.Action == routineAction && d.Review == "" ||
		(d.Action == routineAction || d.Action == waitAction) && d.Review > r.input.Day
}
