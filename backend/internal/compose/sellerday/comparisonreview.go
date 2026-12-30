// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// ReferenceAction binds a human expectation to one fact before either answer is shown.
type ReferenceAction struct {
	Fact, Expected, Evidence string
	Required                 bool
}

// Judgment scores each part of an action independently.
type Judgment struct {
	Action, Recipient, Date, Evidence            bool
	Missing, Invented, MaterialError, Unresolved bool
}

func (j Judgment) supported() bool {
	return j.Action && j.Recipient && j.Date && j.Evidence && !j.Missing && !j.Invented && !j.MaterialError && !j.Unresolved
}

// ComparisonSummary separates failed and unjudged cases from measured improvements.
// FreshStart repeats the case totals for the live reviews without an earlier answer,
// including cases where the candidate can reuse its own saved decisions.
type ComparisonSummary struct {
	CaseTotals
	Baseline                  ReviewCost
	FirstLive, FirstCandidate time.Duration
	RevisionMismatches        int
	MicrosPerHundredLines     *float64
	LiveP50, LiveP95          time.Duration
	EligibleLines             int
	SpentMicros               int64
	P50, P95                  time.Duration
	UnknownCosts              int
	MeetsReaderTarget         bool
	FreshStart                CaseTotals
}

// CaseTotals counts one set of cases. Its LiveCost covers the live reviews of
// these cases alone; Baseline covers every live review in the window.
type CaseTotals struct {
	lines                                                                                    int
	Eligible, Excluded, Matched, Judged, Unresolved, Improved, Worse, Tied, Required, Failed int
	Live, Candidate                                                                          Quality
	LiveCost, CandidateCost                                                                  ReviewCost
}

func newCaseTotals(excluded int) CaseTotals {
	out := CaseTotals{Eligible: excluded, Excluded: excluded}
	out.LiveCost.Usage.Known = true
	out.CandidateCost.Usage.Known = true
	return out
}

// count reports whether both sides gave a usable answer.
func (out *CaseTotals) count(item *comparisonCaseRecord) bool {
	out.Eligible++
	out.lines += item.lines
	out.LiveCost.add(item.baseline)
	out.CandidateCost.add(item.candidateCost())
	matched := item.candidate != nil && !item.failed
	if matched {
		out.Matched++
	} else {
		out.Failed++
	}
	if item.scores != nil {
		out.countActions(item)
	}
	return matched
}

func (out *CaseTotals) finish() {
	out.Unresolved = out.Eligible - out.Excluded - out.Judged
	out.LiveCost.ratios(out.lines, out.Live.Supported)
	out.CandidateCost.ratios(out.lines, out.Candidate.Supported)
}

// Quality counts actions so a busy day cannot hide several missed requests.
type Quality struct{ Supported, Missing, Invented, MaterialErrors int }

func (q *Quality) count(j Judgment, required bool) {
	if required && j.supported() {
		q.Supported++
	}
	if j.Missing {
		q.Missing++
	}
	if j.Invented {
		q.Invented++
	}
	if j.MaterialError {
		q.MaterialErrors++
	}
}

func (c *Comparison) reference(ctx context.Context, id ids.UUID, actions []ReferenceAction) error {
	c.mu.Lock()
	item := c.cases[id]
	c.mu.Unlock()
	if item == nil || item.check(ctx) != nil {
		return apperrors.ErrNotFound
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if item.candidate == nil || item.reference != nil || len(actions) == 0 || len(actions) > 256 {
		return apperrors.ErrInvalidArgument
	}
	if err := validateReference(item.facts, actions); err != nil {
		return err
	}
	item.reference = slices.Clone(actions)
	return nil
}

// BlindAnswer uses the same aliases as the evidence.
type BlindAnswer struct {
	First     string
	Decisions []homereview.Decision
}

// BlindPair keeps a stable random order for repeated reads of one example.
type BlindPair [2]BlindAnswer

func (c *Comparison) answers(ctx context.Context, id ids.UUID) (BlindPair, error) {
	c.mu.Lock()
	item := c.cases[id]
	if item == nil || item.reference == nil || item.candidate == nil {
		c.mu.Unlock()
		return BlindPair{}, apperrors.ErrNotFound
	}
	pair := BlindPair{{item.first[0], slices.Clone(item.live)}, {item.first[1], slices.Clone(item.candidate)}}
	if item.reversed {
		pair[0], pair[1] = pair[1], pair[0]
	}
	c.mu.Unlock()
	if item.check(ctx) != nil {
		return BlindPair{}, apperrors.ErrNotFound
	}
	return pair, nil
}

func (c *Comparison) recordScores(ctx context.Context, id ids.UUID, scores [][2]Judgment) error {
	if _, err := c.answers(ctx, id); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	item := c.cases[id]
	if item.scores != nil {
		return apperrors.ErrConflict
	}
	if len(scores) != len(item.reference) {
		return apperrors.ErrInvalidArgument
	}
	item.scores = slices.Clone(scores)
	for i, pair := range scores {
		if item.reversed {
			item.scores[i] = [2]Judgment{pair[1], pair[0]}
		}
		for side, answer := range [2][]homereview.Decision{item.live, item.candidate} {
			action := item.reference[i]
			if action.Required && !slices.ContainsFunc(answer, func(d homereview.Decision) bool { return d.ID == action.Fact }) {
				item.scores[i][side].Missing = true
			}
		}
		if pair[0].MaterialError || pair[1].MaterialError {
			c.stopped = true
			c.cancel()
		}
	}
	return nil
}

func (out *CaseTotals) countActions(item *comparisonCaseRecord) {
	resolved := true
	for i, pair := range item.scores {
		live, candidate := pair[0], pair[1]
		required := item.reference[i].Required
		if required {
			out.Required++
		}
		out.Live.count(live, required)
		out.Candidate.count(candidate, required)
		if live.Unresolved || candidate.Unresolved {
			resolved = false
			continue
		}
		if !required {
			continue
		}
		switch {
		case live.supported() == candidate.supported():
			out.Tied++
		case candidate.supported():
			out.Improved++
		default:
			out.Worse++
		}
	}
	if resolved {
		out.Judged++
	}
}

func (out ComparisonSummary) betterAdvice() bool {
	return out.Candidate.Supported > out.Live.Supported && out.Candidate.Invented <= out.Live.Invented &&
		out.Candidate.Missing == 0 && out.Candidate.MaterialErrors == 0
}

func (c *Comparison) summary() ComparisonSummary {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.summaryLocked()
}

func (c *Comparison) summaryLocked() ComparisonSummary {
	out := ComparisonSummary{CaseTotals: newCaseTotals(c.excluded), FreshStart: newCaseTotals(c.freshExcluded), SpentMicros: c.spent}
	out.FirstLive, out.FirstCandidate = c.firstLive, c.firstCandidate
	out.RevisionMismatches = c.mismatches
	out.Baseline = c.baseline
	out.UnknownCosts = c.unknown
	out.EligibleLines = c.lines
	var times, baselineTimes []time.Duration
	for _, item := range c.cases {
		if !item.usage.Known {
			out.UnknownCosts++
		}
		if item.fresh {
			out.FreshStart.count(item)
		}
		if out.count(item) {
			times = append(times, item.duration)
			baselineTimes = append(baselineTimes, item.baseline.Duration)
		}
	}
	out.finish()
	out.FreshStart.finish()
	if n := len(times); n > 0 {
		slices.Sort(times)
		slices.Sort(baselineTimes)
		out.LiveP50 = baselineTimes[(n-1)/2]
		out.LiveP95 = baselineTimes[(95*n-1)/100]
		out.P50 = times[(n-1)/2]
		out.P95 = times[(95*n-1)/100]
	}
	c.finishReport(&out)
	return out
}

func (c *Comparison) finishReport(out *ComparisonSummary) {
	out.Baseline.ratios(out.EligibleLines, out.Live.Supported)
	if out.UnknownCosts == 0 && out.EligibleLines > 0 && c.pending == 0 && !c.busy {
		rate := float64(out.SpentMicros) * 100 / float64(out.EligibleLines)
		out.MicrosPerHundredLines = &rate
	}
	out.MeetsReaderTarget = !c.stopped && c.pending == 0 && !c.now().Before(c.plan.End) && out.Matched >= c.plan.Minimum && out.Unresolved == 0 && out.Excluded == 0 &&
		out.UnknownCosts == 0 && out.Failed == 0 && out.EligibleLines > 0 && out.CandidateCost.Requests >= 0 &&
		out.CandidateCost.Requests < out.Baseline.Requests && out.betterAdvice()
}

// ReviewExample omits the answers until the reviewer commits a reference.
type ReviewExample struct {
	ID       ids.UUID
	Evidence string
}

func (c *Comparison) owner(ctx context.Context) bool {
	p, ok := principal.Actor(ctx)
	return ok && p.Type == principal.PrincipalHuman && p.UserID == c.plan.Reviewer
}

// Examples omits both answers. Opening either answer seals the reference first.
func (c *Comparison) Examples(ctx context.Context) ([]ReviewExample, error) {
	if !c.owner(ctx) {
		return nil, apperrors.ErrPermissionDenied
	}
	c.mu.Lock()
	var pending []*comparisonCaseRecord
	for _, item := range c.cases {
		if item.candidate != nil && item.reference == nil {
			pending = append(pending, item)
		}
	}
	c.mu.Unlock()
	var examples []ReviewExample
	for _, item := range pending {
		if item.check(ctx) == nil {
			examples = append(examples, ReviewExample{item.id, item.evidence})
		}
	}
	return examples, nil
}

// Compare seals the reference on first read. Pass nil to reopen the same pair.
func (c *Comparison) Compare(ctx context.Context, id ids.UUID, reference []ReferenceAction) (BlindPair, error) {
	if !c.owner(ctx) {
		return BlindPair{}, apperrors.ErrPermissionDenied
	}
	if reference != nil {
		if err := c.reference(ctx, id, reference); err != nil {
			return BlindPair{}, err
		}
	}
	return c.answers(ctx, id)
}

// Judge accepts a single assessment in the order the reviewer saw.
func (c *Comparison) Judge(ctx context.Context, id ids.UUID, scores [][2]Judgment) error {
	if !c.owner(ctx) {
		return apperrors.ErrPermissionDenied
	}
	if err := c.recordScores(ctx, id, scores); err != nil {
		return err
	}
	c.saveProgress()
	if err := c.storageError(); err != nil {
		return fmt.Errorf("score recorded in memory but not saved: %w", err)
	}
	return nil
}

// Report returns aggregate costs and scores without record content.
func (c *Comparison) Report(ctx context.Context) (ComparisonSummary, error) {
	if !c.owner(ctx) {
		return ComparisonSummary{}, apperrors.ErrPermissionDenied
	}
	return c.summary(), c.storageError()
}

func validateReference(facts map[string]string, actions []ReferenceAction) error {
	seen := map[string]bool{}
	for _, action := range actions {
		if action.Fact == "" || seen[action.Fact] || strings.TrimSpace(action.Expected) == "" || strings.TrimSpace(action.Evidence) == "" || len(action.Expected)+len(action.Evidence) > 4096 {
			return apperrors.ErrInvalidArgument
		}
		seen[action.Fact] = true
	}
	for _, fact := range facts {
		if !seen[fact] {
			return apperrors.ErrInvalidArgument
		}
		delete(seen, fact)
	}
	if len(seen) != 0 {
		return apperrors.ErrInvalidArgument
	}
	return nil
}
