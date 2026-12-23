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
		{"direct candidate", OwnerEvidence{Role: "direct", Flags: Signals{}, Strong: request}, Ranking{"yes", "no", "yes"}},
		{"list assignment", OwnerEvidence{Role: "direct", Flags: Signals{"bulk": true}, Strong: request}, Ranking{"no", "no", "no"}},
		{"copied", OwnerEvidence{Role: "copy", Flags: Signals{}, Strong: request}, Ranking{"yes", "no", "no"}},
		{"unassigned share", OwnerEvidence{Role: "direct", Flags: Signals{"auto": true, "service": true}, Strong: receipt, Context: request}, Ranking{"no", "no", "no"}},
		{"contract delivery", OwnerEvidence{Role: "direct", Flags: Signals{"auto": true, "service": true, "document": true}, Strong: receipt, Context: private}, Ranking{"yes", "yes", "no"}},
		{"retained objection", OwnerEvidence{Role: "direct", Flags: Signals{}, Decision: &OwnerVote{Work: "no", Protection: "yes", Action: "no"}, Strong: receipt}, Ranking{"no", "yes", "no"}},
		{"calendar response", OwnerEvidence{Role: "direct", Flags: Signals{"calendar": true}, Strong: request}, Ranking{"no", "no", "no"}},
		{"review correction", OwnerEvidence{Role: "direct", Flags: Signals{}, Decision: request, Review: receipt}, Ranking{"no", "no", "no"}},
		{"local assignment", OwnerEvidence{Role: "direct", LocalWork: true, LocalAssignment: true, Flags: Signals{}, Decision: receipt}, Ranking{"yes", "no", "yes"}},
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
	if err != nil || len(got) != 1 || got[0] != (Ranking{labelAbstain, labelYes, labelAbstain}) {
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
	vote := &OwnerVote{Work: "no", Action: "yes"}
	e := OwnerEvidence{Readable: true, Role: "direct", Decision: vote}
	if got := e.rank(); got.Work != "yes" || got.ActionCandidate != "yes" {
		t.Fatalf("unguided %+v", got)
	}
	e.Guided = true
	if got := e.rank(); got.Work != "no" || got.ActionCandidate != "yes" {
		t.Fatalf("guided %+v", got)
	}
}
