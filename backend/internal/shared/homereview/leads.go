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
	return len(r.inheritedReads)+len(r.Reads) < MaxReadProofs
}

// VerifyLeadReads checks aliases that may change even within one day.
func (in Input) VerifyLeadReads(ctx context.Context, now time.Time, check func(context.Context, time.Time, Input) func([]ReadProof) bool) Input {
	in.verifiedLeadReads = nil
	p := in.Prior
	if check == nil || !in.priorEligible(now) || !p.UsedTools || len(p.LeadEvidence) == 0 {
		return in
	}
	// Verification needs all current facts, including leads that would
	// disappear from the prompt if we treated the proof as valid already.
	replay := in
	replay.Prior = &Result{Reader: p.Reader, Day: in.Day, Labels: Labels{Records: p.Labels.Records}}
	verify := check(ctx, now, replay)
	if verify == nil {
		return in
	}
	if len(p.Reads) > 1 && p.hasSingleReadBatch() {
		// Separate model calls never saw each other's observations.
		for i := range p.Reads {
			if verify(p.Reads[i : i+1]) {
				in.verifiedLeadReads = append(in.verifiedLeadReads, p.Reads[i])
			}
		}
	} else if verify(p.Reads) {
		in.verifiedLeadReads = p.Reads
	}
	return in
}

// The seller's local day and sync timestamps are not sales evidence. The
// scheduler discards previous advice when the reader's authority changes.
func (r *Review) leadDigest(f Fact) string {
	return fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%t/%#v/%q", r.input.Policy, r.input.Language, r.dueReached(f), f, r.dependencies[f.ID])))
}

func (r *Review) reuseLead(f Fact, prior *Decision) bool {
	if r.leadEvidence == nil {
		r.leadEvidence = make(map[string]string)
	}
	// Rotation needs the full roster. Only fingerprint new leads that make the cut.
	r.leadEvidence[f.ID] = ""
	if prior == nil || prior.Action == unknownAction && prior.LeadIntent != unclearIntent {
		return false
	}
	reads, saved := r.input.Prior.leadBatch(f.ID)
	digest := r.leadDigest(f)
	if saved != digest || slices.ContainsFunc(reads, func(read ReadProof) bool { return !slices.Contains(r.input.verifiedLeadReads, read) }) {
		r.leadEvidence[f.ID] = timelineOnly + digest
		return false
	}
	d := *prior
	if !r.withinAdviceAge(d) {
		return false
	}
	if d.Review != "" && d.Review <= r.input.Day {
		if d.Action != waitAction {
			return false
		}
		d.Action, d.Review = checkFirst, ""
		d.NextStep = langcopy.For(r.input.Language).Say(handoffWords.FollowUp)
		d.fitLeadReason(r.input.Language)
	}
	if d.JudgedDay != r.input.Day && d.relative() {
		return false
	}
	r.leadEvidence[f.ID] = batchEvidence(digest, reads)
	if len(r.inheritedReads) == 0 {
		r.inheritedReads = reads
	} else if len(reads) > 0 && !slices.Equal(r.inheritedReads, reads) {
		// Both slots are needed. Preserve alias order for replay.
		r.inheritedReads = r.input.verifiedLeadReads
	}
	r.reused = append(r.reused, d)
	return true
}

// A missing proof invalidates the assessment even if another batch still verifies.
func (p Result) leadBatch(id string) ([]ReadProof, string) {
	saved := p.LeadEvidence[id]
	if digest, ok := strings.CutPrefix(saved, timelineOnly); ok {
		return nil, digest
	}
	key, digest, tagged := strings.Cut(saved, ":")
	if !tagged {
		// Older decisions depend on the entire chain.
		return p.Reads, saved
	}
	for i, read := range p.Reads {
		if key == read.Digest {
			return p.Reads[i : i+1], digest
		}
	}
	if len(p.Reads) > 1 && saved == batchEvidence(digest, p.Reads) {
		return p.Reads, digest
	}
	return nil, ""
}

func (p Result) hasSingleReadBatch() bool {
	for id := range p.LeadEvidence {
		if reads, _ := p.leadBatch(id); len(reads) == 1 {
			return true
		}
	}
	return false
}

// One batch can depend on every record opened during its own model run.
func batchEvidence(digest string, reads []ReadProof) string {
	if len(reads) == 0 {
		return timelineOnly + digest
	}
	keys := []string{reads[0].Digest}
	for i := 1; i < len(reads); i++ {
		if reads[i] != reads[i-1] {
			keys = append(keys, reads[i].Digest)
		}
	}
	return strings.Join(keys, "+") + ":" + digest
}

const timelineOnly = "timeline:"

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
