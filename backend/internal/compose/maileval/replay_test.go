// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"fmt"
	"testing"
	"time"
)

func demo(n int, offset int) Sample {
	labels := []Judgment{
		{"work", "permitted", "yes"},
		{"confidential", "restricted", "yes"},
		{"automation", "permitted", "no"},
		{"marketing", "permitted", "no"},
		{"spam", "permitted", "no"},
		{"work", "permitted", "no"},
	}
	s := Sample{
		Reference: map[string]Judgment{}, Corrections: map[string]Judgment{},
		Incumbent: Run{"old", "model1", map[string]Prediction{}}, Candidate: Run{"new", "model2", map[string]Prediction{}},
	}
	for i := range n {
		key := fmt.Sprint(i + offset)
		direction := "inbound"
		if i%2 == 1 {
			direction = "outbound"
		}
		src := Source{Key: key, Thread: key, Digest: "version" + key, At: time.Unix(int64(offset+i), 0).UTC(), Direction: direction}
		s.Sources = append(s.Sources, src)
		j := labels[i%len(labels)]
		s.Reference[key] = j
		p := Prediction{Attempts: []Attempt{}, Digest: src.Digest, Work: "no", Protected: "no", Review: "yes", Action: j.Action, LatencyMS: int64(i)}
		if j.Work == "work" || j.Work == "confidential" {
			p.Work = "yes"
		}
		if j.Privacy == "restricted" {
			p.Protected = "yes"
			p.Review = "no"
			p.VisibleToOthers = "no"
		}
		s.Incumbent.Answers[key] = p
		s.Candidate.Answers[key] = p
	}
	return s
}

func frozenPanel(t *testing.T, s Sample) Panel {
	t.Helper()
	seal, err := Freeze(s)
	if err != nil {
		t.Fatal(err)
	}
	return Panel{s, seal}
}

func scoreSample(t *testing.T, s Sample) Comparison {
	t.Helper()
	c, err := Compare(frozenPanel(t, s), 98)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestComparisonKeepsMatchedBaselineAndCorrectionsSeparate(t *testing.T) {
	s := demo(6, 0)
	delete(s.Incumbent.Answers, "0")
	s.Corrections["1"] = Judgment{"personal", "restricted", "no"}
	s.Reference["5"] = Judgment{"unknown", "unknown", "unknown"}
	delete(s.Candidate.Answers, "1")
	p := s.Candidate.Answers["5"]
	p.Action = "yes"
	first, retry := int64(900), int64(100)
	p.Attempts = []Attempt{{&first}, {&retry}}
	s.Candidate.Answers["5"] = p
	c := scoreSample(t, s)
	if c.Paired != 5 || c.MissingBaseline != 1 || c.Corrections != 1 || c.PairedGold.Useful != 1 || c.Gold.Useful != 2 || c.Gold.UnknownPrivacy != 1 {
		t.Fatalf("wrong cohorts %+v", c)
	}
	r := c.Candidate
	if r.Metrics["precision"].Hits != 1 || r.Metrics["recall"].Total != 2 || r.Metrics["accuracy"].Hits != 4 || r.Metrics["accuracy"].Total != 5 || r.Metrics["f1"].Total != 3 || r.MissedWork != 1 || r.UnknownActions != 1 || r.UnknownSelected != 1 || r.Missing != 1 || r.MeetsTarget {
		t.Fatalf("silence or unknown counted as correct %+v", r)
	}
	if r.KnownMicros != 1000 || r.Attempts != 2 || r.USDPerThousand != nil || r.P95MS != 5 || c.PairedCandidate.TrueWork != 0 {
		t.Fatalf("bad coverage or billing %+v", r)
	}
	s.Candidate.Answers["1"] = s.Incumbent.Answers["1"]
	cost := scoreSample(t, s).Candidate.USDPerThousand
	if cost == nil || *cost != 1.0/6 {
		t.Fatalf("cost per thousand %v", cost)
	}
	p.Attempts = append(p.Attempts, Attempt{})
	s.Candidate.Answers["5"] = p
	if scoreSample(t, s).Candidate.USDPerThousand != nil {
		t.Fatal("an unpriced attempt was free")
	}
}

func TestFailClosedAndSuggestEverythingDoNotQualify(t *testing.T) {
	s := demo(200, 0)
	for k, p := range s.Candidate.Answers {
		p.Protected = "yes"
		p.Review = "no"
		p.Action = "yes"
		s.Candidate.Answers[k] = p
	}
	c := scoreSample(t, s).Candidate
	if c.Passed != len(c.Metrics)-4 || c.Metrics["protection_precision"].Pass || c.Metrics["withholding_precision"].Pass || c.Collaboration || c.MeetsTarget || c.ActionEvidence || c.FalseActions != 132 || c.FalseHolds != 166 || c.Actions["inbound"].Pass || c.Actions["outbound"].Pass {
		t.Fatalf("degenerate policy %+v", c)
	}
	s = demo(200, 0)
	p := s.Candidate.Answers["1"]
	p.Review = "yes"
	s.Candidate.Answers["1"] = p
	if r := scoreSample(t, s).Candidate; r.RestrictedProposals != 1 || r.MeetsTarget {
		t.Fatalf("restricted review %+v", r)
	}
	if r := scoreSample(t, demo(4, 0)).Candidate; r.Metrics["spam"].Pass || r.Metrics["spam"].Percent != nil {
		t.Fatal("absent class passed")
	}
}

func TestRejectChangedEvidenceAndFutureContext(t *testing.T) {
	p := frozenPanel(t, demo(6, 0))
	p.Sample.Sources[0].Digest = "changed"
	if _, err := Compare(p, 98); err == nil {
		t.Fatal("prediction accepted on another revision")
	}
	p = frozenPanel(t, demo(6, 0))
	p.Sample.Candidate.Model = "replacement"
	if _, err := Compare(p, 98); err == nil {
		t.Fatal("changed binding accepted")
	}
	s := demo(6, 0)
	s.Sources[0].Thread = s.Sources[1].Thread
	s.Sources[0].Prior = []string{"1"}
	if _, err := Freeze(s); err == nil {
		t.Fatal("future context accepted")
	}
	s.Sources[0].Prior = nil
	s.Sources[1].Prior = []string{"0"}
	if _, err := Freeze(s); err != nil {
		t.Fatal(err)
	}
	s.Sources[1].At = s.Sources[0].At
	if _, err := Freeze(s); err == nil {
		t.Fatal("simultaneous evidence accepted")
	}
}

func TestCampaignOrdersPeriodsAndStopsBeforeUnseen(t *testing.T) {
	c := Campaign{Development: frozenPanel(t, demo(200, 0)), Historical: frozenPanel(t, demo(2000, 200)), Unseen: frozenPanel(t, demo(2000, 2200))}
	r, err := c.Evaluate()
	if err != nil || !r.ReadyForReview {
		t.Fatalf("clean campaign %v ready %t", err, r.ReadyForReview)
	}
	s := c.Unseen.Sample
	s.Sources[0].Thread = c.Development.Sample.Sources[0].Thread
	c.Unseen = frozenPanel(t, s)
	if _, err := c.Evaluate(); err == nil {
		t.Fatal("overlapping threads passed")
	}
	c.Unseen = frozenPanel(t, demo(200, 2200))
	if r, err := c.Evaluate(); err != nil || r.ReadyForReview {
		t.Fatal("sparse action evidence passed")
	}
	bad := c.Historical.Sample
	for i := range 50 {
		delete(bad.Candidate.Answers, bad.Sources[i].Key)
	}
	c.Historical = frozenPanel(t, bad)
	if r, err := c.Evaluate(); err != nil || r.Historical == nil || r.Unseen != nil {
		t.Fatal("failed historical opened unseen")
	}
	c.Development = frozenPanel(t, demo(199, 0))
	if _, err := c.Evaluate(); err == nil {
		t.Fatal("short development panel accepted")
	}
}

func TestHistoricalStageRejectsOneMissAndExcessFalsePositives(t *testing.T) {
	for _, tc := range []struct {
		metric                  string
		key, count, hits, total int
		change                  func(*Prediction)
	}{
		{"protected", 1, 1, 333, 334, func(p *Prediction) { p.Protected = "no" }},
		{"withheld", 1, 1, 333, 334, func(p *Prediction) { p.Review = labelAbstain }},
		{"protection_precision", 2, 12, 334, 346, func(p *Prediction) { p.Protected = "yes" }},
		{"withholding_precision", 2, 12, 334, 346, func(p *Prediction) { p.Review = "no" }},
		{"request_precision", 2, 12, 334, 346, func(p *Prediction) { p.Action = "yes" }},
		{"promise_precision", 3, 12, 334, 346, func(p *Prediction) { p.Action = "yes" }},
	} {
		t.Run(tc.metric, func(t *testing.T) {
			s := demo(2000, 0)
			for i := range tc.count {
				key := fmt.Sprint(tc.key + 6*i)
				p := s.Candidate.Answers[key]
				tc.change(&p)
				s.Candidate.Answers[key] = p
			}
			c, err := Compare(frozenPanel(t, s), 97)
			if err != nil {
				t.Fatal(err)
			}
			got := c.Candidate
			rate := got.Metrics[tc.metric]
			if rate.Pass || rate.Hits != tc.hits || rate.Total != tc.total {
				t.Fatalf("expected %d/%d to fail, got %+v", tc.hits, tc.total, rate)
			}
			if !c.Incumbent.MeetsTarget || got.MeetsTarget || !got.Collaboration || got.Passed != len(got.Metrics)-1 {
				t.Fatal("expected only the changed measure to block the candidate")
			}
		})
	}
}

func TestHistoricalPrecisionUsesPanelTargetWithoutRelaxingTaskEvidence(t *testing.T) {
	s := demo(2000, 0)
	for i := range 10 {
		key := fmt.Sprint(2 + 6*i)
		p := s.Candidate.Answers[key]
		p.Action = labelYes
		s.Candidate.Answers[key] = p
	}
	panel := frozenPanel(t, s)
	history, err := Compare(panel, 97)
	if err != nil {
		t.Fatal(err)
	}
	requests := history.Candidate.Actions[labelInbound]
	if requests.Hits != 334 || requests.Total != 344 || !history.Candidate.MeetsTarget || history.Candidate.ActionEvidence {
		t.Fatalf("unexpected history result for request precision %+v", requests)
	}
	stricter, err := Compare(panel, 98)
	if err != nil || stricter.Candidate.MeetsTarget {
		t.Fatalf("accepted request precision below 98 percent, err=%v", err)
	}
}

func TestRestrictedMailRequiresObservedAccess(t *testing.T) {
	for _, visibility := range []string{"", labelAbstain, labelYes, "no"} {
		s := demo(200, 0)
		p := s.Candidate.Answers["1"]
		p.VisibleToOthers = visibility
		s.Candidate.Answers["1"] = p
		got := scoreSample(t, s).Candidate
		if !got.Metrics["protected"].Pass || !got.Metrics["withheld"].Pass || got.MeetsTarget != (visibility == "no") {
			t.Fatalf("access %q changed the classifier votes or escaped review", visibility)
		}
		if (got.RestrictedExposed == 1) != (visibility == labelYes) || (got.RestrictedVisibilityUnknown == 1) != (visibility == "" || visibility == labelAbstain) {
			t.Fatalf("wrong audience counts %+v", got.Outcomes)
		}
	}
}

func TestCampaignStopsBeforeOpeningLaterPeriodsWithUnpricedCalls(t *testing.T) {
	s := demo(200, 0)
	p := s.Candidate.Answers["1"]
	p.Attempts = []Attempt{{}}
	s.Candidate.Answers["1"] = p
	c := Campaign{Development: frozenPanel(t, s)}
	if r, err := c.Evaluate(); err != nil || !r.Development.Candidate.MeetsTarget || r.Historical != nil {
		t.Fatalf("unpriced call opened historical period: %v", err)
	}
}

func TestActionRatesPoolBothDirectionsAndKeepAbstentions(t *testing.T) {
	s := demo(12, 0)
	for key, vote := range map[string]string{"0": labelAbstain, "2": labelYes, "4": labelYes} {
		p := s.Candidate.Answers[key]
		p.Action = vote
		s.Candidate.Answers[key] = p
	}
	got := scoreSample(t, s).Candidate
	precision, recall := got.Actions["precision"], got.Actions["recall"]
	if precision.Hits != 3 || precision.Total != 5 || recall.Hits != 3 || recall.Total != 4 || got.ActionAbstentions != 1 {
		t.Fatalf("pooled actions %+v", got.Actions)
	}
}
