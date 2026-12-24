// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import (
	"math"
	"testing"
)

func TestFirstPassRoutesOnAvailableEvidence(t *testing.T) {
	no := OwnerVote{Work: "no", Protection: "no", Action: "no"}
	conflicting := OwnerVote{Work: "no", Protection: "yes", Action: "yes"}
	private := OwnerVote{Work: "no", Protection: "yes", Action: "no"}
	work := OwnerVote{Work: "yes", Protection: "no", Action: "no"}
	uncertain := OwnerVote{Work: "yes", Protection: labelAbstain, Action: "no"}
	sure := OwnerConfidence{.95, .95, .95}
	maybe := OwnerConfidence{.6, .8, .95}
	weak := OwnerConfidence{.85, .85, .6}
	reply := Signals{"authenticated": true, "reply": true}
	sender := Signals{"authenticated": true}
	share := Signals{"authenticated": true, "auto": true, "service": true, "shareNotice": true}
	for _, tc := range []struct {
		name, role string
		flags      Signals
		vote       OwnerVote
		confidence OwnerConfidence
		followup   OwnerStage
		want       Ranking
	}{
		{"confident exclusion", "direct", reply, no, sure, "", Ranking{"no", "no", "no", false}},
		{"weak work exclusion", "direct", reply, no, maybe, ContextStage, Ranking{"yes", "yes", "no", false}},
		{"weak privacy exclusion", "unknown", sender, no, OwnerConfidence{.95, .89, .95}, ContextStage, Ranking{"no", "yes", "no", false}},
		{"weak action with no recipient proof", "unknown", sender, conflicting, weak, "", Ranking{"no", "yes", "no", false}},
		{"direct request", "direct", sender, conflicting, weak, ReviewStage, Ranking{"yes", "yes", "yes", false}},
		{"request in conversation", "unknown", reply, conflicting, weak, ReviewStage, Ranking{"yes", "yes", "yes", false}},
		{"strong action", "unknown", sender, conflicting, sure, ReviewStage, Ranking{"yes", "yes", "yes", false}},
		{"protected personnel signature", "direct", Signals{"signature": true, "personnel": true}, private, maybe, ContextStage, Ranking{"yes", "yes", "no", false}},
		{"protected document", "direct", Signals{"authenticated": true, "document": true, "financial": true, "reply": true}, private, maybe, ContextStage, Ranking{"yes", "yes", "no", false}},
		{"private forwarded file", "author", Signals{"sent": true, "document": true, "forward": true, "reply": true}, private, maybe, ContextStage, Ranking{"yes", "yes", "no", false}},
		{"unverified share content", "direct", share, work, maybe, ReviewStage, Ranking{"yes", "yes", "yes", false}},
		{"uncertain share privacy", "direct", share, uncertain, maybe, ReviewStage, Ranking{"yes", "yes", "yes", false}},
		{"comment", "direct", Signals{"authenticated": true, "auto": true, "service": true, "discussion": true}, work, sure, "", Ranking{"yes", "no", "no", false}},
		{"mixed notice", "direct", Signals{"authenticated": true, "auto": true, "service": true, "shareNotice": true, "discussion": true}, work, sure, ReviewStage, Ranking{"yes", "yes", "yes", false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := OwnerEvidence{Readable: true, Role: tc.role, Direction: labelInbound, Flags: tc.flags}
			if tc.role == "author" {
				row.Direction = "outbound"
			}
			seen := OwnerStage("")
			got, err := RouteOwnerMail(row, false, func(stage OwnerStage) (OwnerVote, error) {
				if stage == DecisionStage {
					vote := tc.vote
					vote.Confidence = &tc.confidence
					return vote, nil
				}
				seen = stage
				return OwnerVote{Work: "yes", Protection: "yes", Action: "yes", Topic: "business"}, nil
			})
			if err != nil || seen != tc.followup || got != tc.want {
				t.Fatalf("stage %q, ranking %+v, error %v", seen, got, err)
			}
		})
	}
}

func TestOwnerConfidenceMustCoverAllThreeQuestions(t *testing.T) {
	row := OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{}}
	for _, c := range []OwnerConfidence{{.9, .9, 0}, {.9, 1.1, .9}, {-.1, .9, .9}, {math.NaN(), .9, .9}} {
		_, err := RouteOwnerMail(row, false, func(stage OwnerStage) (OwnerVote, error) {
			if stage != DecisionStage {
				t.Fatal("used invalid scores for a follow-up")
			}
			return OwnerVote{Work: "yes", Protection: "no", Action: "yes", Confidence: &c}, nil
		})
		if err == nil {
			t.Fatalf("accepted invalid scores %v", c)
		}
	}
}

func TestCurrentMailCuesStayLocalToTheReadableMessage(t *testing.T) {
	e := OwnerEvidence{Readable: true, Role: "author", Direction: "outbound", Flags: Signals{"sent": true, "reply": true, "document": true}}
	for _, tc := range []struct{ subject, body, key string }{
		{"Re: Account", "Please sign in again.", "security"},
		{"Re: Vertrag", "Die Anlage ist vertraulich.", "sensitive"},
		{"Re: Hợp đồng", "Tài liệu bảo mật.", "sensitive"},
	} {
		if !e.WithCurrentText(tc.subject, tc.body).Flags[tc.key] {
			t.Errorf("missing %s cue for %s", tc.key, tc.subject)
		}
	}
	for _, body := range []string{"See https://example.org/sign-in/secret", "Thanks.\n\n> Enter a password. This contract is confidential."} {
		if e.WithCurrentText("Re: contract", body).Flags.has("security", "sensitive") {
			t.Error("classified a link or a quote")
		}
	}
	if e.Flags.has("security", "sensitive") {
		t.Fatal("mutated the input evidence")
	}
	e.Readable = false
	if e.WithCurrentText("Re: account", "Enter a password").Flags["security"] {
		t.Error("read protected text")
	}
	e = OwnerEvidence{Readable: true, Role: "direct", Direction: labelInbound, Flags: Signals{"auto": true, "service": true}}
	if e.WithCurrentText("Shared document", "Shared a comment").Flags.has("discussion", "shareNotice") {
		t.Error("trusted an unverified service")
	}
	e.Flags["authenticated"] = true
	if e.WithCurrentText("Shared document", "Shared a comment").Flags.has("discussion", "shareNotice") {
		t.Fatal("service wording established a notice or a discussion")
	}
}

func TestReplayUsesOnlyTheFirstVotesOwnConfidence(t *testing.T) {
	local := OwnerEvidence{
		Readable: true, Role: "direct", Direction: labelInbound,
		Flags: Signals{"auto": true, "service": true, "authenticated": true},
	}
	delete(local.Flags, "service")
	local = local.WithCurrentText("共有", "ファイルを共有しました。")
	no := OwnerVote{Work: "no", Protection: "no", Action: "no"}
	vote := OwnerVote{Work: "yes", Protection: "no", Action: "no", Confidence: &OwnerConfidence{.55, .9, .95}}
	one := int64(1)
	calls := map[OwnerStage]RecordedCall{
		DecisionStage: {Vote: &vote, Attempts: []Attempt{{&one}}},
		ReviewStage:   {Vote: &no, Attempts: []Attempt{{&one}}},
	}
	sample := RouteSample{RetainedMicros: 8, Rows: []RouteRecord{{Local: local, Calls: calls}}}
	fast, err := ReplayOwnerRoutes(sample)
	if err != nil || fast.Attempts != 2 || len(fast.Rankings) != 1 || fast.Rankings[0] != (Ranking{"no", "no", "no", false}) {
		t.Fatalf("unrecognized machine mail: %+v %v", fast, err)
	}
	vote.Confidence = nil
	full, err := ReplayOwnerRoutes(sample)
	if err != nil || full.Attempts != 2 || len(full.Rankings) != 1 || full.Rankings[0] != fast.Rankings[0] {
		t.Fatalf("missing first-pass scores: %+v %v", full, err)
	}
	no.Confidence = &OwnerConfidence{.9, .95, .98}
	if _, err := ReplayOwnerRoutes(sample); err == nil {
		t.Fatal("accepted first-pass scores on the independent review")
	}
}
