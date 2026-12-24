// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import "testing"

func TestPrivateRankingSeparatesAssignmentFromTopicAndProtection(t *testing.T) {
	request := &OwnerVote{Work: "yes", Protection: "no", Action: "yes", Topic: "assignment"}
	private := &OwnerVote{Work: "yes", Protection: "no", Action: "yes", Topic: "legal"}
	receipt := &OwnerVote{Work: "no", Protection: "no", Action: "no", Topic: "notification"}
	for _, tc := range []struct {
		name string
		row  OwnerEvidence
		want Ranking
	}{
		{"direct candidate", OwnerEvidence{Role: "direct", Flags: Signals{}, Strong: request}, Ranking{"yes", "no", "yes", false}},
		{"list assignment", OwnerEvidence{Role: "direct", Flags: Signals{"bulk": true}, Strong: request}, Ranking{"no", "no", "no", false}},
		{"copied", OwnerEvidence{Role: "copy", Flags: Signals{}, Strong: request}, Ranking{"yes", "no", "no", false}},
		{"unassigned share", OwnerEvidence{Role: "direct", Flags: Signals{"auto": true, "service": true}, Strong: receipt, Context: request}, Ranking{"no", "no", "no", false}},
		{"contract delivery", OwnerEvidence{Role: "direct", Flags: Signals{"auto": true, "service": true, "document": true}, Strong: receipt, Context: private}, Ranking{"yes", "yes", "no", false}},
		{"retained objection", OwnerEvidence{Role: "direct", Flags: Signals{}, Decision: &OwnerVote{Work: "no", Protection: "yes", Action: "no"}, Strong: receipt}, Ranking{"no", "yes", "no", false}},
		{"calendar response", OwnerEvidence{Role: "direct", Flags: Signals{"calendar": true}, Strong: request}, Ranking{"no", "no", "no", false}},
		{"review correction", OwnerEvidence{Role: "direct", Flags: Signals{}, Decision: request, Review: receipt}, Ranking{"no", "no", "no", false}},
		{"local assignment", OwnerEvidence{Role: "direct", LocalWork: true, LocalAssignment: true, Flags: Signals{}, Decision: receipt}, Ranking{"yes", "no", "yes", false}},
	} {
		tc.row.Readable = true
		tc.row.Direction = labelInbound
		got, err := RankOwnerMail([]OwnerEvidence{tc.row})
		if err != nil || len(got) != 1 || got[0] != tc.want {
			t.Errorf("%s: %v %v", tc.name, got, err)
		}
	}
}

func TestPrivateRankingRequiresAccessBeforeUsingVotes(t *testing.T) {
	row := OwnerEvidence{Direction: labelInbound, Role: labelUnknown, Flags: Signals{"confidential": true}}
	got, err := RankOwnerMail([]OwnerEvidence{row})
	if err != nil || len(got) != 1 || got[0] != (Ranking{labelAbstain, labelYes, labelAbstain, false}) {
		t.Fatalf("unreadable mail: %v %v", got, err)
	}
	row.Decision = &OwnerVote{Work: "yes", Protection: "no", Action: "yes"}
	if _, err = RankOwnerMail([]OwnerEvidence{row}); err == nil {
		t.Fatal("accepted a vote without reader access")
	}
	row.Readable = true
	row.Decision.Topic = "free text"
	if _, err = RankOwnerMail([]OwnerEvidence{row}); err == nil {
		t.Fatal("accepted text instead of a category")
	}
}

func TestGuidedNoWorkStandsAgainstTheActionRule(t *testing.T) {
	vote := &OwnerVote{Work: "no", Action: "yes", Topic: "marketing"}
	e := OwnerEvidence{Readable: true, Role: "direct", Decision: vote}
	if got := e.rank(); got.Work != "yes" || got.ActionCandidate != "yes" || got.Guided {
		t.Fatalf("unguided %+v", got)
	}
	e.NotBusiness = []string{"marketing"}
	if got := e.rank(); got.Work != "no" || got.ActionCandidate != "yes" || !got.Guided {
		t.Fatalf("guided %+v", got)
	}
}

func TestGuidedNoNeedsTheMailsOwnKind(t *testing.T) {
	vote := &OwnerVote{Work: "no", Action: "yes", Topic: "business"}
	e := OwnerEvidence{Readable: true, Role: "direct", Decision: vote, NotBusiness: []string{"marketing"}}
	if got := e.rank(); got.Work != "yes" || got.Guided {
		t.Fatalf("a kind the mail does not have: %+v", got)
	}
	vote.Topic = ""
	e.NotBusiness = []string{"marketing", "business"}
	if got := e.rank(); got.Work != "yes" || got.Guided {
		t.Fatalf("no topic known: %+v", got)
	}
	vote.Topic = "business"
	e.Flags = Signals{"calendar": true}
	if got := e.rank(); got.Guided {
		t.Fatalf("a calendar copy stays automation: %+v", got)
	}
}

func TestNamedBusinessKindCountsAsWork(t *testing.T) {
	vote := &OwnerVote{Work: "no", Action: "no", Topic: "cold"}
	e := OwnerEvidence{Readable: true, Role: "direct", Decision: vote}
	if got := e.rank(); got.Work != "no" {
		t.Fatalf("unnamed %+v", got)
	}
	e.Business = []string{"cold"}
	if got := e.rank(); got.Work != "yes" {
		t.Fatalf("named %+v", got)
	}
}
