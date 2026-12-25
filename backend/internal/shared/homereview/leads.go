// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

// NeedsModel excludes leads whose current evidence has already been assessed.
func (r *Review) NeedsModel() bool { return len(r.input.Facts) > len(r.reused) }

// CanReadRecord reserves room for inherited proofs before offering a new read.
func (r *Review) CanReadRecord() bool {
	inherited := 0
	if len(r.reused) > 0 && r.input.Prior != nil {
		inherited = len(r.input.Prior.Reads)
	}
	return inherited+len(r.Reads) < MaxReadProofs
}

func (in Input) reusableLeads(now time.Time) bool {
	p := in.Prior
	return p != nil && p.Reader == in.Reader && p.SourcesKnown() && !p.At.After(now) && len(p.LeadEvidence) > 0 && p.replayable()
}

// VerifyLeadReads checks aliases that may change even within one day.
func (in Input) VerifyLeadReads(ctx context.Context, now time.Time, check func(context.Context, time.Time, Input) func([]ReadProof) bool) Input {
	p := in.Prior
	if check == nil || !in.reusableLeads(now) || !p.UsedTools {
		return in
	}
	// Verification needs all current facts, including leads that would
	// disappear from the prompt if we treated the proof as valid already.
	replay := in
	replay.Prior = &Result{Reader: p.Reader, Day: in.Day, Labels: Labels{Records: p.Labels.Records}}
	verify := check(ctx, now, replay)
	in.verifiedLeadReads = verify != nil && verify(p.Reads)
	return in
}

func (in Input) leadAdvice(now time.Time) map[string]Decision {
	p := in.Prior
	if !in.reusableLeads(now) || (p.UsedTools && !in.verifiedLeadReads) {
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
	digest := fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%t/%#v", r.input.Policy, r.input.Language, r.dueReached(f), f)))
	r.leadEvidence[f.ID] = digest
	d, ok := prior[f.ID]
	if !ok || r.input.Prior.LeadEvidence[f.ID] != digest {
		return false
	}
	if d.Action == waitAction && d.Review != "" && d.Review <= r.input.Day {
		d.Action, d.Review = checkFirst, ""
		d.NextStep = langcopy.For(r.input.Language).Say(handoffWords.FollowUp)
		d.fitLeadReason(r.input.Language)
	}
	r.reused = append(r.reused, d)
	return true
}

const (
	unclearIntent  = "unclear"
	buyerIntent    = "buyer"
	optOutIntent   = "opt_out"
	declinedIntent = "declined"
)

// LeadIntents supplies both the constrained answer schema and its reader.
func LeadIntents() []string {
	return []string{buyerIntent, "vendor", "recruitment", "spam", "prospect", "non_sales", unclearIntent, optOutIntent, declinedIntent}
}

// LeadEngagements describe evidence, independently of the lead's potential.
func LeadEngagements() []string {
	return []string{"commercial", "networking", "rejection", "colleague", "irrelevant", "uncertain"}
}

// LeadReason also reads reviews saved before the separate context and next step.
func (d Decision) LeadReason() string {
	return strings.Join(strings.Fields(d.Happened+" "+d.Why+" "+d.NextStep), " ")
}

func (d Decision) explainsHistory() bool {
	return d.Engagement != "" && strings.TrimSpace(d.Happened) != "" && strings.TrimSpace(d.Why) != "" && strings.TrimSpace(d.NextStep) != ""
}

// Reserve the action first. Count separators and the ellipsis within the limit.
func (d *Decision) fitLeadReason(language string) {
	if utf8.RuneCountInString(d.LeadReason()) <= longestReason {
		return
	}
	// Never clip an instruction halfway through a condition. A next step that
	// cannot stand by itself within the limit needs a human check.
	if utf8.RuneCountInString(d.NextStep) > longestReason {
		d.NextStep = langcopy.For(language).Say(handoffWords.Unreviewed)
	}
	left := longestReason
	if d.NextStep != "" {
		left -= utf8.RuneCountInString(d.NextStep) + 1
	}
	reserve := min(80, utf8.RuneCountInString(d.Why))
	if reserve > 0 {
		reserve++
	}
	d.Happened = fitPart(d.Happened, left-reserve)
	if d.Happened != "" {
		left -= utf8.RuneCountInString(d.Happened) + 1
	}
	d.Why = fitPart(d.Why, left)
	if utf8.RuneCountInString(d.LeadReason()) > longestReason {
		d.Why, d.Happened, d.NextStep = langcopy.For(language).Say(handoffWords.Unreviewed), "", ""
	}
}

func fitPart(s string, room int) string {
	if room <= 1 {
		return ""
	}
	if utf8.RuneCountInString(s) <= room {
		return s
	}
	return textcut.Runes(s, room-1) + "…"
}

func (d *Decision) describeLead(f Fact) {
	if f.Kind != leadKind {
		d.Engagement, d.Happened, d.NextStep = "", "", ""
		return
	}
	if !slices.Contains(LeadEngagements(), d.Engagement) {
		d.Engagement = ""
	}
	if f.HistoryOnly {
		// A past note cannot create an urgent obligation or a new deal.
		d.SuggestDeal = false
		if d.Action == actNow || d.Action == checkFirst || d.Action == waitAction {
			d.Action, d.Review = routineAction, ""
		}
	}
}

// The quotation is needed only while validating the model response.
type modelDecision struct {
	Decision
	DealQuote string `json:"deal_quote,omitempty"`
}

func (m modelDecision) grounded(f *Fact, language string) Decision {
	d := m.Decision
	d.describeLead(*f)
	if f.Kind != leadKind {
		d.LeadIntent, d.SuggestDeal = "", false
		return d
	}
	if d.Engagement == "commercial" && !slices.ContainsFunc(f.BuyerEvidence, m.quotes) &&
		!slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Keep && m.quotes(e.Text) }) {
		d.Engagement = "uncertain"
	}
	if d.LeadIntent == optOutIntent || d.LeadIntent == declinedIntent {
		m.Decision = d
		return m.refusal(f, language)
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
		slices.ContainsFunc(f.BuyerEvidence, m.quotes)
	return d
}

// HasLeads limits qualification instructions to leads the model actually sees.
func (r *Review) HasLeads() bool { return r.hasLeads }

func (m modelDecision) quotes(message string) bool {
	return utf8.RuneCountInString(values.CollapseSpace(m.DealQuote)) >= 8 && values.Quoted(message, m.DealQuote)
}

// A refusal applies only to the lead's inferred response clock. A
// separately recorded promise remains its own obligation.
func (m modelDecision) refusal(f *Fact, language string) Decision {
	d := m.Decision
	d.LeadIntent, d.SuggestDeal = unclearIntent, false
	if d.Action != skipAction || len(f.BuyerEvidence) == 0 || !m.quotes(f.BuyerEvidence[0]) {
		return d
	}
	if correspondence.RefusalOnly(f.BuyerEvidence[0]) {
		f.Obligation, d.LeadIntent, d.Engagement = false, "non_sales", "rejection"
	} else if f.Obligation && slices.ContainsFunc(f.Entries, func(e Entry) bool { return e.Record != "" }) {
		// A partial quote cannot clear the reply. Keep the linked conversation
		// open for review without repeating a possible misreading.
		d.Happened, d.NextStep, d.Engagement = "", "", ""
		d.Action, d.Why = routineAction, langcopy.For(language).Say(handoffWords.Refusal)
	}
	return d
}
