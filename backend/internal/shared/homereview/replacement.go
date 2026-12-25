// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"errors"
	"time"
)

// Replacement checks whether the prior review left a question open at capacity.
// Only an explicit refresh may retry an unclear obligation on the same evidence.
func (in Input) Replacement(now time.Time) (Input, bool, error) {
	p := in.Prior
	if p == nil || p.ReplacementAttempted || !p.Inherited || len(p.Reads) != MaxReadProofs || p.Reader != in.Reader || p.Revision != in.Revision {
		return in, false, nil
	}
	unclear := make(map[string]bool)
	for _, d := range p.Decisions {
		unclear[d.ID] = d.LeadIntent == unclearIntent
	}
	for _, f := range in.Facts {
		if f.Obligation && unclear[f.ID] {
			in.Prior, in.QuietDeals, in.verifiedLeadReads = nil, nil, false
			candidate, err := Prepare(in, now)
			if err != nil {
				return in, false, err
			}
			if candidate.input.Partial || len(candidate.input.Facts) != len(in.Facts) {
				return in, false, errors.New("home review deferred: the complete assessment exceeds the evidence limit")
			}
			return in, true, nil
		}
	}
	return in, false, nil
}

// CoversReplacement requires an answer for the entire mixed group.
func (in Input) CoversReplacement(result Result) bool {
	if result.Inherited || result.Partial || len(result.Unassessed) != 0 || in.losesPriority(result) {
		return false
	}
	resolved := make(map[string]bool)
	for _, d := range result.Decisions {
		resolved[d.ID] = d.Action != unknownAction && !d.PriorityOnly && d.LeadIntent != unclearIntent
	}
	for _, f := range in.Facts {
		if !resolved[f.ID] {
			return false
		}
	}
	return true
}
