// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"time"
)

// NeedsModel excludes leads whose current evidence has already been assessed.
func (r *Review) NeedsModel() bool { return len(r.input.Facts) > len(r.reused) }

func (in Input) leadAdvice(now time.Time) map[string]Decision {
	p := in.Prior
	if p == nil || p.Reader != in.Reader || p.At.After(now) || len(p.LeadEvidence) == 0 {
		return nil
	}
	out := make(map[string]Decision, len(p.LeadEvidence))
	for _, d := range p.Decisions {
		if p.LeadEvidence[d.ID] != "" && d.Action != "unknown" {
			out[d.ID] = d
		}
	}
	return out
}

// The seller's local day and sync timestamps are not sales evidence. The
// scheduler discards previous advice when the reader's authority changes.
func (r *Review) reuseLead(f Fact, prior map[string]Decision) bool {
	if r.leadEvidence == nil {
		r.leadEvidence = make(map[string]string)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%#v", r.input.Language, f)))
	r.leadEvidence[f.ID] = digest
	d, ok := prior[f.ID]
	if !ok || r.input.Prior.LeadEvidence[f.ID] != digest {
		return false
	}
	if d.Action == "wait" && d.Review != "" && d.Review <= r.input.Day {
		d.Action, d.Review = checkFirst, ""
	}
	r.reused = append(r.reused, d)
	return true
}
