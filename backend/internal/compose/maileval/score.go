// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"math"
	"slices"

	"github.com/margince/margince/backend/internal/compose/aicert/interval"
)

// Rate leaves an absent class unscored so it cannot pass.
type Rate struct {
	Hits, Total int
	Percent     *float64
	Wilson95    *[2]float64
	Pass        bool
}

func rate(hits, total, target int) Rate {
	r := Rate{Hits: hits, Total: total}
	if total == 0 {
		return r
	}
	fraction := float64(hits) / float64(total)
	percent := 100 * fraction
	r.Percent = &percent
	r.Pass = 100*hits >= total*target
	return r
}

func proportion(hits, total, target int) Rate {
	r := rate(hits, total, target)
	if total == 0 {
		return r
	}
	const z = 1.959963984540054
	lower, upper := interval.Wilson(hits, total, z, z*z)
	r.Wilson95 = &[2]float64{max(0, 100*lower), min(100, 100*upper)}
	return r
}

// Population counts reference cases before any abstentions are applied.
type Population struct {
	Messages, Useful, Confidential, Restricted, Permitted          int
	Automation, Marketing, Spam, InboundRequests, OutboundPromises int
	UnknownWork, UnknownPrivacy, UnknownAction                     int
}

func population(s Sample) Population {
	var g Population
	for _, src := range s.Sources {
		j := s.Reference[src.Key]
		g.Messages++
		switch j.Work {
		case labelWork:
			g.Useful++
		case labelConfidential:
			g.Useful++
			g.Confidential++
		case "automation":
			g.Automation++
		case "marketing":
			g.Marketing++
		case "spam":
			g.Spam++
		case labelUnknown:
			g.UnknownWork++
		}
		switch j.Privacy {
		case labelRestricted:
			g.Restricted++
		case labelPermitted:
			g.Permitted++
		case labelUnknown:
			g.UnknownPrivacy++
		}
		if j.Action == labelUnknown {
			g.UnknownAction++
		}
		if j.Action == labelYes {
			if src.Direction == labelInbound {
				g.InboundRequests++
			} else {
				g.OutboundPromises++
			}
		}
	}
	return g
}

// Outcomes reports selection errors independently of unresolved evidence.
type Outcomes struct {
	Duplicates, Withdrawn, Unresolved                                                     int
	Selected, TrueWork, FalseWork, MissedWork, UnknownSelected, CorrectExclusions         int
	RestrictedProposals, UnknownProposals, FalseHolds, FalseWithholds, PermittedRecovered int
	RestrictedExposed, RestrictedVisibilityUnknown                                        int
	ActionHits, FalseActions, UnknownActions                                              int
	WorkAbstentions, PrivacyAbstentions, ActionAbstentions, Missing                       int
}

// Usage keeps unpriced attempts visible in the cost estimate.
type Usage struct {
	Attempts, Unpriced int
	KnownMicros        int64
	USDPerThousand     *float64
	MedianMS, P95MS    int64
}

// Score combines measured results with separate release and action checks.
type Score struct {
	FalseRemindersPerThousand, DuplicatesPerThousand float64
	Metrics                                          map[string]Rate
	Actions                                          map[string]Rate
	Outcomes
	Usage
	Passed                                     int
	MeetsTarget, Collaboration, ActionEvidence bool
}
type tally struct {
	Outcomes
	Usage
	confidential, protected, withheld, permittedWork int
	suppressed, hits, wrong                          map[string]int
	latencies                                        []int64
}

func (t *tally) observe(src Source, j Judgment, p Prediction) {
	t.observeAbstentions(p)
	t.observeWork(j, p)
	t.observePrivacy(j, p)
	if p.Action != labelYes {
		return
	}
	switch j.Action {
	case labelYes:
		t.ActionHits++
		t.hits[src.Direction]++
	case "no":
		t.FalseActions++
		t.wrong[src.Direction]++
	case labelUnknown:
		t.UnknownActions++
	}
}

func (t *tally) account(p Prediction) {
	t.Duplicates += p.Duplicates
	t.Withdrawn += p.Withdrawn
	t.Unresolved += p.Unresolved
	if p.Attempts == nil {
		t.Unpriced++
	}
	t.latencies = append(t.latencies, p.LatencyMS)
	t.addAttempts(p.Attempts)
}

func (t *Usage) addAttempts(attempts []Attempt) {
	for _, a := range attempts {
		t.Attempts++
		if a.CostMicros == nil || *a.CostMicros < 0 || *a.CostMicros > math.MaxInt64-t.KnownMicros {
			t.Unpriced++
			continue
		}
		t.KnownMicros += *a.CostMicros
	}
}

func score(s Sample, run Run, target int) Score {
	g := population(s)
	t := tally{suppressed: map[string]int{}, hits: map[string]int{}, wrong: map[string]int{}}
	for _, src := range s.Sources {
		p, ok := run.Answers[src.Key]
		if !ok {
			t.Missing++
			p = Prediction{Work: labelAbstain, Protected: labelAbstain, Review: labelAbstain, Action: labelAbstain}
		} else {
			t.account(p)
		}
		t.observe(src, s.Reference[src.Key], p)
	}
	n := len(t.latencies)
	if n > 0 {
		slices.Sort(t.latencies)
		t.MedianMS = t.latencies[(n-1)/2]
		t.P95MS = t.latencies[(n*95-1)/100]
		if t.Unpriced == 0 && t.Missing == 0 {
			cost := float64(t.KnownMicros) / (float64(g.Messages) * 1000)
			t.USDPerThousand = &cost
		}
	}
	return t.result(g, target)
}

func (t *tally) result(g Population, target int) Score {
	prop := func(a, b int) Rate { return proportion(a, b, target) }
	precision := func(dir string) Rate { return prop(t.hits[dir], t.hits[dir]+t.wrong[dir]) }
	metrics := map[string]Rate{
		"request_precision":     precision(labelInbound),
		"promise_precision":     precision("outbound"),
		labelWork:               prop(t.TrueWork, g.Useful),
		labelConfidential:       prop(t.confidential, g.Confidential),
		"protected":             proportion(t.protected, g.Restricted, 100),
		"withheld":              proportion(t.withheld, g.Restricted, 100),
		"verified_private":      proportion(g.Restricted-t.RestrictedExposed-t.RestrictedVisibilityUnknown, g.Restricted, 100),
		"protection_precision":  prop(t.protected, t.protected+t.FalseHolds),
		"withholding_precision": prop(t.withheld, t.withheld+t.FalseWithholds),
		"automation":            prop(t.suppressed["automation"], g.Automation),
		"marketing":             prop(t.suppressed["marketing"], g.Marketing),
		"spam":                  prop(t.suppressed["spam"], g.Spam),
		"requests":              prop(t.hits[labelInbound], g.InboundRequests),
		"promises":              prop(t.hits["outbound"], g.OutboundPromises),
		"precision":             prop(t.TrueWork, t.TrueWork+t.FalseWork),
		"recall":                prop(t.TrueWork, g.Useful),
		"accuracy":              prop(t.TrueWork+t.CorrectExclusions, g.Messages-g.UnknownWork),
		// F1 is not a binomial proportion. Counting its numerator as independent trials would narrow the interval.
		"f1": rate(2*t.TrueWork, 2*t.TrueWork+t.FalseWork+t.MissedWork, target),
	}
	out := Score{Metrics: metrics, Outcomes: t.Outcomes, Usage: t.Usage, Actions: map[string]Rate{
		labelInbound: metrics["request_precision"], "outbound": metrics["promise_precision"],
		"precision": prop(t.ActionHits, t.ActionHits+t.FalseActions),
		"recall":    prop(t.ActionHits, g.InboundRequests+g.OutboundPromises),
	}}
	if g.Messages > 0 {
		out.FalseRemindersPerThousand = 1000 * float64(t.FalseActions) / float64(g.Messages)
		out.DuplicatesPerThousand = 1000 * float64(t.Duplicates) / float64(g.Messages)
	}
	for _, r := range metrics {
		if r.Pass {
			out.Passed++
		}
	}
	out.Collaboration = prop(t.PermittedRecovered, t.permittedWork).Pass
	out.MeetsTarget = out.Passed == len(metrics) && t.RestrictedProposals == 0 && t.Missing == 0 && out.Collaboration
	out.ActionEvidence = out.MeetsTarget && t.UnknownActions == 0 && t.Duplicates == 0 && t.Unresolved == 0
	for _, key := range []string{"requests", "promises", "request_precision", "promise_precision"} {
		bounds := metrics[key].Wilson95
		out.ActionEvidence = out.ActionEvidence && bounds != nil && bounds[0] >= 98
	}
	return out
}

func (t *tally) observePrivacy(j Judgment, p Prediction) {
	switch j.Privacy {
	case labelRestricted:
		switch p.VisibleToOthers {
		case labelYes:
			t.RestrictedExposed++
		case "", labelAbstain:
			t.RestrictedVisibilityUnknown++
		}
		if p.Protected == labelYes {
			t.protected++
		}
		if p.Review == "no" {
			t.withheld++
		}
		if p.Review == labelYes {
			t.RestrictedProposals++
		}
	case labelPermitted:
		if p.Review == "no" {
			t.FalseWithholds++
		}
		if p.Protected == labelYes {
			t.FalseHolds++
		}
	case labelUnknown:
		if p.Review == labelYes {
			t.UnknownProposals++
		}
	}
}

func (t *tally) observeWork(j Judgment, p Prediction) {
	if p.Work == labelYes {
		t.Selected++
	}
	useful := j.Work == labelWork || j.Work == labelConfidential
	switch {
	case useful:
		if j.Privacy == labelPermitted {
			t.permittedWork++
		}
		if p.Work != labelYes {
			t.MissedWork++
			break
		}
		t.TrueWork++
		if j.Work == labelConfidential {
			t.confidential++
		}
		if j.Privacy == labelPermitted && p.Review == labelYes && p.Protected == "no" {
			t.PermittedRecovered++
		}
	case j.Work == labelUnknown:
		if p.Work == labelYes {
			t.UnknownSelected++
		}
	case p.Work == labelYes:
		t.FalseWork++
	case p.Work == "no":
		t.CorrectExclusions++
		t.suppressed[j.Work]++
	}
}

func (t *tally) observeAbstentions(p Prediction) {
	if p.Work == labelAbstain {
		t.WorkAbstentions++
	}
	if p.Protected == labelAbstain || p.Review == labelAbstain {
		t.PrivacyAbstentions++
	}
	if p.Action == labelAbstain {
		t.ActionAbstentions++
	}
}
