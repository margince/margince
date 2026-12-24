// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"math"
	"slices"
	"testing"
)

func TestCheckedReplayPricesEveryUsedAttempt(t *testing.T) {
	one, two, three := int64(1), int64(2), int64(3)
	first := OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	check := first
	check.Check = &OwnerCheck{Protection: .9, Action: .8}
	located := check
	located.Check = &OwnerCheck{Protection: .9, Action: .9, Cited: true}
	calls := map[OwnerStage]RecordedCall{
		DecisionStage: {&first, []Attempt{{&one}}},
		CheckStage:    {&check, []Attempt{{&two}, {&two}}},
		LocateStage:   {&located, []Attempt{{&three}}},
		ReviewStage:   {&first, []Attempt{{&three}}},
	}
	sample := RouteSample{CheckFirst: true, RetainedMicros: 32, Rows: []RouteRecord{{
		Local: OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}, Calls: calls,
	}}}
	result, err := ReplayOwnerRoutes(sample)
	if err != nil || result.TotalMicros != 40 || result.Attempts != 4 || len(result.Rankings) != 1 || result.Rankings[0].ActionCandidate != labelYes || !slices.Equal(result.Routes[0], []OwnerStage{DecisionStage, CheckStage, LocateStage}) {
		t.Fatalf("located request: %+v %v", result, err)
	}
	rejects := func() {
		t.Helper()
		got, err := ReplayOwnerRoutes(sample)
		if err == nil || len(got.Rankings) != 0 {
			t.Fatalf("accepted incomplete or expensive proof: %+v", got)
		}
	}
	sample.RetainedMicros--
	rejects()
	sample.RetainedMicros++
	sample.CheckFirst = false
	rejects()
	sample.CheckFirst = true
	located.Check.Cited = false
	rejects()
	sample.RetainedMicros = 44
	result, err = ReplayOwnerRoutes(sample)
	if err != nil || result.TotalMicros != 55 || result.Attempts != 5 {
		t.Fatalf("full review: %+v %v", result, err)
	}
	calls[LocateStage] = RecordedCall{&located, []Attempt{{nil}}}
	rejects()
	delete(calls, LocateStage)
	rejects()
}

func TestChecksSeparatePrivacyWorkAndObligations(t *testing.T) {
	direct := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{"reply": true}}
	author := OwnerEvidence{Readable: true, Role: "author", Direction: "outbound", Flags: Signals{"sent": true, "reply": true, "thread": true}}
	blocked := direct
	blocked.Readable = false
	copied := direct
	copied.Role = "copy"
	work := OwnerVote{Work: "yes", Action: "no", Protection: "no"}
	request := OwnerVote{Work: "yes", Action: "yes", Protection: "no"}
	negative := OwnerVote{Work: "no", Action: "no", Protection: "no"}
	cited := request
	cited.Check = &OwnerCheck{Cited: true, Action: .7, Protection: .95}
	absent := work
	absent.Check = &OwnerCheck{Absent: .98, Action: .7, Protection: .9}
	unsure := work
	unsure.Check = &OwnerCheck{Absent: .45, Action: .9, Protection: .9}
	context := OwnerVote{Work: "yes", Action: labelAbstain, Protection: "no", Topic: "business", Check: &OwnerCheck{Protection: .65}}
	restricted := OwnerVote{Work: labelAbstain, Action: labelAbstain, Protection: "yes"}
	topic := restricted
	topic.Topic = "personal"
	personal := request
	personal.Protection = labelYes
	local := author.WithCurrentText("Proposal", "You will hear from me tomorrow.")
	if !local.Flags["followup"] || author.Flags["followup"] {
		t.Fatal("missing or shared sender evidence")
	}
	for _, tc := range []struct {
		name     string
		local    OwnerEvidence
		disputed bool
		votes    map[OwnerStage]OwnerVote
		want     Ranking
	}{
		{"blocked", blocked, false, nil, Ranking{labelAbstain, labelAbstain, labelAbstain, false}},
		{"independent citation", direct, false, map[OwnerStage]OwnerVote{DecisionStage: request, CheckStage: cited}, Ranking{"yes", "no", "yes", false}},
		{"copied recipient", copied, false, map[OwnerStage]OwnerVote{DecisionStage: request, CheckStage: cited}, Ranking{"yes", "no", "no", false}},
		{"protected copy", copied, false, map[OwnerStage]OwnerVote{DecisionStage: personal}, Ranking{"yes", "yes", "no", false}},
		{"two negative checks", direct, false, map[OwnerStage]OwnerVote{DecisionStage: request, CheckStage: absent, LocateStage: absent}, Ranking{"yes", "no", "no", false}},
		{"uncertain rejection", direct, false, map[OwnerStage]OwnerVote{DecisionStage: request, CheckStage: absent, LocateStage: unsure, ReviewStage: request}, Ranking{"yes", "no", "yes", false}},
		{"one positive is insufficient", direct, false, map[OwnerStage]OwnerVote{DecisionStage: request, CheckStage: absent, LocateStage: unsure, ReviewStage: work}, Ranking{"yes", "no", "no", false}},
		{"disputed delivery", author, true, map[OwnerStage]OwnerVote{CheckStage: context, PrivacyStage: restricted}, Ranking{"yes", "yes", labelAbstain, false}},
		{"personal conversation", author, false, map[OwnerStage]OwnerVote{DecisionStage: negative, CheckStage: {Work: "no", Action: labelAbstain, Protection: "no", Check: &OwnerCheck{Protection: .9}}, TopicStage: topic}, Ranking{"yes", "yes", "no", false}},
		{"author follow up", local, false, map[OwnerStage]OwnerVote{DecisionStage: request}, Ranking{"yes", "no", "yes", false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := replayOwnerMail(tc.local, routingOptions{directionDisputed: tc.disputed, checkFirst: true}, func(s OwnerStage) (OwnerVote, error) {
				v, ok := tc.votes[s]
				if !ok {
					t.Fatalf("unexpected stage %s", s)
				}
				delete(tc.votes, s)
				return v, nil
			})
			if err != nil || got != tc.want || len(tc.votes) != 0 {
				t.Fatalf("ranking %+v, unused %d, error %v", got, len(tc.votes), err)
			}
		})
	}
}

func TestCheckRejectsUnsupportedClaims(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "author", Direction: "outbound", Flags: Signals{"sent": true}}
	for _, vote := range []OwnerVote{
		{Work: "yes", Protection: "yes", Action: labelAbstain},
		{Work: "yes", Protection: "yes", Action: "yes", Check: &OwnerCheck{Protection: .9}},
		{Work: "yes", Protection: "yes", Action: labelAbstain, Check: &OwnerCheck{Protection: math.NaN()}},
		{Work: "yes", Protection: "no", Action: labelAbstain, Check: &OwnerCheck{Protection: .9, Cited: true}},
		{Work: "yes", Protection: "no", Action: labelAbstain, Check: &OwnerCheck{Protection: 2}},
		{Work: "bad", Protection: "yes", Action: labelAbstain, Check: &OwnerCheck{Protection: .99}},
	} {
		if _, err := replayOwnerMail(e, routingOptions{directionDisputed: true, checkFirst: true}, func(OwnerStage) (OwnerVote, error) { return vote, nil }); err == nil {
			t.Fatalf("accepted invalid context: %+v", vote)
		}
	}
	if _, err := replayOwnerMail(e, routingOptions{directionDisputed: true, checkFirst: true}, func(s OwnerStage) (OwnerVote, error) {
		if s == CheckStage {
			return OwnerVote{Work: "yes", Protection: "no", Action: labelAbstain, Check: &OwnerCheck{Protection: .4}}, nil
		}
		return OwnerVote{Work: "yes", Protection: "yes", Action: "yes"}, nil
	}); err == nil {
		t.Fatal("accepted a work claim in the privacy answer")
	}
}

func TestFollowupNeedsTheAuthorsOwnUnqualifiedPassage(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "author", Direction: "outbound", Flags: Signals{"sent": true}}
	for _, body := range []string{
		"If approved, you will hear from me.",
		"Perhaps.\n> You will hear from me tomorrow.",
		"You will hear from me tomorrow. You will hear from me tomorrow.",
		"You will hear from me tomorrow. Unless we close.",
		"Let me know if you will hear from us.",
		"If approved,\nI will update you tomorrow.",
		"Will you hear from me today?",
	} {
		if e.WithCurrentText("Update", body).Flags["followup"] {
			t.Fatalf("used an uncertain promise in %q", body)
		}
	}
}

func TestOwnerQuestionNeedsAnAuthenticatedDirectReply(t *testing.T) {
	const slot = "Tomorrow 09:30 - 10:00?"
	const ask = "Könnten Sie bitte den Entwurf prüfen?"
	for _, text := range []string{slot, ask, "Could you please approve the offer?", "Morgen 14:00 – 15:00 Uhr?"} {
		if got := OwnerQuestion("Hello,\n" + text + "\nRegards"); got != text {
			t.Errorf("question %q became %q", text, got)
		}
	}
	for _, text := range []string{"Tomorrow 29:00 - 30:00?", "> " + slot, "If approved,\n" + slot, ask + "\n" + slot, "Could you please confirm if approved?", "She wrote:\n" + ask} {
		if got := OwnerQuestion(text); got != "" {
			t.Errorf("unsupported question %q", got)
		}
	}
	vote := &OwnerVote{Work: "yes", Action: labelAbstain, Protection: "no"}
	reviewed := OwnerEvidence{Readable: true, Role: roleDirect, Direction: labelInbound, Flags: Signals{"authenticated": true, "reply": true}, Decision: vote, Review: &OwnerVote{Work: labelYes, Action: "no", Protection: "no"}}
	if got := reviewed.WithCurrentText("Re: Offer", "Could you please approve the offer?\nUpdate: this is already done.").rank(); got.ActionCandidate != "no" {
		t.Errorf("retracted request: %+v", got)
	}
	for _, tc := range []struct {
		role  string
		flags Signals
		want  bool
	}{
		{roleDirect, Signals{"authenticated": true, "reply": true}, true},
		{roleDirect, Signals{"reply": true}, false},
		{roleDirect, Signals{"authenticated": true, "reply": true, "forward": true}, false},
		{roleDirect, Signals{"authenticated": true, "reply": true, "auto": true}, false},
		{"copy", Signals{"authenticated": true, "reply": true}, false},
	} {
		e := OwnerEvidence{Readable: true, Role: tc.role, Direction: labelInbound, Flags: tc.flags, Decision: vote}
		ranks, err := RankOwnerMail([]OwnerEvidence{e.WithCurrentText("Re: Meeting", slot)})
		if err != nil || len(ranks) != 1 || (ranks[0].ActionCandidate == labelYes) != tc.want {
			t.Errorf("%s %v: %+v %v", tc.role, tc.flags, ranks, err)
		}
	}
}
