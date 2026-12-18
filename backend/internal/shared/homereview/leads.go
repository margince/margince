// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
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
		// Withheld content stays unclear until access or evidence changes.
		if p.LeadEvidence[d.ID] != "" && (d.Action != unknownAction || d.LeadIntent == unclearIntent) {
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
	due, err := time.Parse(time.RFC3339, f.Due)
	reached := f.Due != "" && f.Due <= r.input.Day
	if err == nil {
		reached = deadline.Arrived(&due, r.now)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%t/%#v", r.input.Policy, r.input.Language, reached, f)))
	r.leadEvidence[f.ID] = digest
	d, ok := prior[f.ID]
	if !ok || r.input.Prior.LeadEvidence[f.ID] != digest {
		return false
	}
	if d.Action == waitAction && d.Review != "" && d.Review <= r.input.Day {
		d.Action, d.Review = checkFirst, ""
	}
	r.reused = append(r.reused, d)
	return true
}

const (
	unclearIntent = "unclear"
	buyerIntent   = "buyer"
)

// LeadIntents supplies both the constrained answer schema and its reader.
func LeadIntents() []string {
	return []string{buyerIntent, "vendor", "recruitment", "spam", "prospect", "non_sales", unclearIntent}
}

// The quotation is needed only while validating the model response.
type modelDecision struct {
	Decision
	DealQuote string `json:"deal_quote,omitempty"`
}

func (m modelDecision) grounded(f Fact) Decision {
	d := m.Decision
	if f.Kind != leadKind {
		d.LeadIntent, d.SuggestDeal = "", false
		return d
	}
	if d.LeadIntent != "" && !slices.Contains(LeadIntents(), d.LeadIntent) {
		d.LeadIntent = unclearIntent
	}
	if d.LeadIntent == buyerIntent && !slices.ContainsFunc(f.BuyerEvidence, func(s string) bool { return strings.TrimSpace(s) != "" }) {
		d.LeadIntent = unclearIntent
	}
	// A seller's own offer, another lead's request or a stray word cannot
	// support a deal. Keep the underlying action even if the citation fails.
	d.SuggestDeal = d.SuggestDeal && d.LeadIntent == buyerIntent && d.hasAdvice() &&
		utf8.RuneCountInString(values.CollapseSpace(m.DealQuote)) >= 8 && slices.ContainsFunc(f.BuyerEvidence, func(message string) bool { return values.Quoted(message, m.DealQuote) })
	return d
}

// HasLeads limits qualification instructions to leads the model actually sees.
func (r *Review) HasLeads() bool { return r.hasLeads }
