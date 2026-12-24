// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"slices"
	"testing"
)

func TestSelectiveReviewKeepsUncertainRepliesPrivateWithinBudget(t *testing.T) {
	one := int64(1)
	vote := OwnerVote{Work: "no", Protection: "no", Action: labelAbstain, Check: &OwnerCheck{Protection: .55}}
	sample := RouteSample{CheckFirst: true, SelectiveReview: true, RetainedMicros: 10, Rows: []RouteRecord{{
		DirectionDisputed: true,
		Local:             OwnerEvidence{Readable: true, Role: labelUnknown, Direction: "outbound", Flags: Signals{"reply": true, "sent": true}},
		Calls:             map[OwnerStage]RecordedCall{CheckStage: {&vote, []Attempt{{&one}, {&one}}}},
	}}}
	out, err := ReplayOwnerRoutes(sample)
	want := Ranking{labelAbstain, labelYes, labelAbstain, false}
	if err != nil || !slices.Equal(out.Rankings, []Ranking{want}) || out.Attempts != 2 ||
		out.ExtraLimitMicros != 2 || out.TotalMicros != 12 {
		t.Fatalf("disputed direction: %+v %v", out, err)
	}
	reject := func() {
		t.Helper()
		if got, err := ReplayOwnerRoutes(sample); err == nil || len(got.Rankings) != 0 {
			t.Fatalf("accepted invalid sample: %+v", got)
		}
	}
	sample.RetainedMicros--
	reject()
	sample.RetainedMicros++
	sample.CheckFirst = false
	reject()
	sample.CheckFirst = true
	sample.SelectiveReview = false
	reject()
	sample.SelectiveReview = true
	delete(sample.Rows[0].Local.Flags, "reply")
	reject()
}

func TestSelectiveReviewOnlySkipsOrdinaryAuthoredReplies(t *testing.T) {
	d := OwnerVote{Work: labelYes, Protection: "no", Action: "no", Confidence: &OwnerConfidence{Work: .85, Protection: .91, Action: .9}}
	e := OwnerEvidence{Readable: true, Role: "author", Direction: "outbound", Flags: Signals{"sent": true, "thread": true, "reply": true}}
	run := func() (Ranking, error) {
		return replayOwnerMail(e, routingOptions{checkFirst: true, selectiveReview: true}, func(s OwnerStage) (OwnerVote, error) {
			if s == DecisionStage {
				return d, nil
			}
			if s != CheckStage {
				t.Fatalf("unexpected stage %s", s)
			}
			return OwnerVote{Work: labelYes, Protection: labelYes, Action: labelAbstain, Check: &OwnerCheck{Protection: .9}}, nil
		})
	}
	if r, err := run(); err != nil || r != (Ranking{labelYes, "no", "no", false}) {
		t.Fatalf("ordinary reply: %v %v", r, err)
	}
	e.Flags["document"] = true
	if r, err := run(); err != nil || r.Protection != labelYes {
		t.Fatalf("missed sensitive document: %v %v", r, err)
	}
	delete(e.Flags, "document")
	d.Confidence = nil
	if r, err := run(); err != nil || r.Protection != labelYes {
		t.Fatalf("no confidence: %v %v", r, err)
	}
}

func TestSelectiveReviewUsesTwoPassageSearches(t *testing.T) {
	direct := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{"authenticated": true}}
	reply, file, notice, unknown := direct, direct, direct, direct
	reply.Flags = Signals{"reply": true, "authenticated": true}
	file.Flags = Signals{"humanFile": true, "authenticated": true}
	notice.Flags = Signals{"auto": true}
	unknown.Role = labelUnknown
	decision := OwnerVote{Work: labelYes, Action: labelYes, Protection: "no", Confidence: &OwnerConfidence{Work: .9, Action: .6, Protection: .8}}
	passage := OwnerVote{Work: labelYes, Action: labelYes, Protection: "no", Check: &OwnerCheck{Action: .8, Protection: .9, End: 23}}
	other := passage
	other.Check = &OwnerCheck{Action: .8, Protection: .9, Start: 2, End: 23}
	absent := OwnerVote{Work: labelYes, Action: "no", Protection: "no", Check: &OwnerCheck{Action: .45, Protection: .9, Absent: .8}}
	full := absent
	full.Check = &OwnerCheck{Action: .7, Protection: .9, Absent: .96}
	cited := passage
	cited.Check = &OwnerCheck{Action: .9, Protection: .9, Cited: true}
	disputed := cited
	disputed.Protection = labelYes
	review := OwnerVote{Work: labelYes, Action: labelYes, Protection: labelYes}
	positive := Ranking{labelYes, "no", labelYes, false}
	negative := Ranking{labelYes, "no", "no", false}
	escalated := Ranking{labelYes, labelYes, labelYes, false}
	for _, tc := range []struct {
		name          string
		mail          OwnerEvidence
		first, second OwnerVote
		want          Ranking
	}{
		{"same passage", direct, passage, passage, positive},
		{"different start", direct, passage, other, escalated},
		{"second search found nothing", direct, passage, full, escalated},
		{"two negative searches", direct, absent, full, negative},
		{"weak second search", direct, absent, absent, escalated},
		{"file delivered", file, absent, absent, negative},
		{"request might be earlier", reply, absent, full, escalated},
		{"confirmed notice", notice, cited, OwnerVote{}, positive},
		{"notice with disputed privacy", notice, disputed, OwnerVote{}, escalated},
		{"missing role and citation", unknown, passage, passage, escalated},
		{"unknown role keeps private candidate", unknown, cited, OwnerVote{}, positive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := routingOptions{checkFirst: true, selectiveReview: true}
			votes := map[OwnerStage]OwnerVote{DecisionStage: decision, CheckStage: tc.first, LocateStage: tc.second, ReviewStage: review}
			got, err := replayOwnerMail(tc.mail, opts, func(s OwnerStage) (OwnerVote, error) { return votes[s], nil })
			if err != nil || got != tc.want {
				t.Fatalf("ranking %v error %v", got, err)
			}
		})
	}
}

func TestSelectiveDocumentContextCannotSupplyAnAssignment(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: labelUnknown, Direction: labelInbound, Flags: Signals{"document": true, "reply": true}}
	opts := routingOptions{checkFirst: true, selectiveReview: true}
	first := OwnerVote{Work: "no", Action: "no", Protection: labelAbstain}
	check := OwnerVote{Work: labelYes, Action: labelAbstain, Protection: labelYes, Topic: "legal", Check: &OwnerCheck{Protection: .9}}
	run := func() (Ranking, error) {
		return replayOwnerMail(e, opts, func(stage OwnerStage) (OwnerVote, error) {
			if stage == DecisionStage {
				return first, nil
			}
			if stage != CheckStage {
				t.Fatalf("unexpected stage %s", stage)
			}
			return check, nil
		})
	}
	if r, err := run(); err != nil || r != (Ranking{labelYes, labelYes, "no", false}) {
		t.Fatalf("document context: %v %v", r, err)
	}
	check.Action = labelYes
	if r, err := run(); err == nil || r != (Ranking{}) {
		t.Fatalf("accepted assignment from context: %v %v", r, err)
	}
}

func TestSelectiveReviewRejectsContradictoryPassageEvidence(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	for _, c := range []OwnerCheck{
		{Protection: .9, Action: .9, Start: -1, End: 4},
		{Protection: .9, Action: .9, Start: 4, End: 4},
		{Protection: .9, Action: .9, Start: 5, End: 3},
		{Protection: .9, Action: .9, End: 4, Absent: .8},
		{Protection: .9, Action: .9, End: 4, Cited: true},
	} {
		opts := routingOptions{checkFirst: true, selectiveReview: true}
		got, err := replayOwnerMail(e, opts, func(s OwnerStage) (OwnerVote, error) {
			v := OwnerVote{Work: labelYes, Action: labelYes, Protection: "no"}
			switch s {
			case CheckStage:
				v.Check = &c
			case LocateStage:
				v.Check = &OwnerCheck{Protection: .9, Action: .9, Cited: true}
			}
			return v, nil
		})
		if err == nil || got != (Ranking{}) {
			t.Fatalf("accepted conflicting evidence %+v", c)
		}
	}
}
