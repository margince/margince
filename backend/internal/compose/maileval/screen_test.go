// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package maileval

import "testing"

func replyEvidence() ScreenEvidence {
	return ScreenEvidence{
		Features: Signals{"in": true, "direct": true, "reply": true, "project": true, "ask": true},
		Language: Signals{"decision": true}, Style: Signals{"explicit": true}, Tags: Signals{"request": true},
		Hints: Signals{}, Relations: Signals{}, History: Signals{}, Meta: Signals{"reply": true, "inbound": true},
		Subject: Signals{"project": true}, Cues: Signals{"ask": true}, Intent: []string{"please", "confirm"},
		Safe: true, WorkVote: "work", ActionVote: "yes", Confidence: .98, ActionConfidence: .96,
	}
}

func TestScreenWorkCanBePrivate(t *testing.T) {
	direct := replyEvidence()
	direct.Features["all_people"] = true
	direct.Features["people"] = true
	calendar := replyEvidence()
	calendar.Features = Signals{"cal": true, "from": true}
	calendar.Meta = Signals{"calendar": true}
	calendar.WorkVote, calendar.ActionVote = "", ""
	calendar.Confidence, calendar.ActionConfidence = 0, 0
	calendar.Language, calendar.Tags = Signals{}, Signals{}
	rows, err := ReplayScreens([]ScreenEvidence{direct, calendar})
	if err != nil {
		t.Fatal(err)
	}
	if rows[0] != (Screen{Work: true, Protected: true, Action: true}) || rows[1].Work || rows[1].Action {
		t.Fatalf("private request or calendar send changed: %+v", rows)
	}
}

func TestScreenRequiresTheSelectedVotes(t *testing.T) {
	low := replyEvidence()
	low.Confidence = .3
	panel := []ScreenEvidence{low, low, replyEvidence(), replyEvidence()}
	panel[1].Review = "WA"
	if _, err := ReplayScreens(panel); err == nil {
		t.Fatal("later tied candidate displaced the first")
	}
	panel[0].Review, panel[1].Review = "WA", ""
	if _, err := ReplayScreens(panel); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "W", "invalid trailing"} {
		panel[0].Review = bad
		if _, err := ReplayScreens(panel); err == nil {
			t.Errorf("accepted review %q", bad)
		}
	}
}

func TestScreenDoesNotAssignCopiedWorkByDefault(t *testing.T) {
	copied := replyEvidence()
	copied.Features = Signals{"in": true, "cc": true, "project": true, "reply": true, "ask": true}
	copied.Style = Signals{}
	copied.Features["direct"] = true
	copied.Actor = "owner_request"
	got, err := ReplayScreens([]ScreenEvidence{copied})
	if err != nil || got[0].Action {
		t.Fatalf("copy: %+v %v", got, err)
	}
}

func TestScreenSeparatesCommitmentFromRecipientQuestion(t *testing.T) {
	sent := replyEvidence()
	sent.Features = Signals{"from": true, "reply": true, "commit": true, "project": true, "question": true}
	sent.Meta = Signals{"reply": true}
	sent.Tags = Signals{"promise": true, "question": true}
	sent.Language = Signals{"promise": true, "future": true}
	sent.ActionVote = "no"
	got, err := ReplayScreens([]ScreenEvidence{sent})
	if err != nil || !got[0].Action {
		t.Fatalf("dual obligation: %+v %v", got, err)
	}
	delete(sent.Tags, "question")
	if _, err := ReplayScreens([]ScreenEvidence{sent}); err == nil {
		t.Fatal("missing actor vote")
	}
	sent.Actor = "other_actor"
	got, err = ReplayScreens([]ScreenEvidence{sent})
	if err != nil || got[0].Action {
		t.Fatalf("other actor: %+v %v", got, err)
	}
}

func TestScreenRejectsInconsistentEvidence(t *testing.T) {
	if _, err := ReplayScreens(nil); err == nil {
		t.Fatal("empty panel")
	}
	for _, change := range []func(*ScreenEvidence){
		func(e *ScreenEvidence) { e.History = nil },
		func(e *ScreenEvidence) { e.Style["queston"] = true },
		func(e *ScreenEvidence) { e.Meta["calendar"] = true },
		func(e *ScreenEvidence) { e.Safe = false },
		func(e *ScreenEvidence) { e.Features["credential"] = true },
		func(e *ScreenEvidence) { e.ActionConfidence = 1.1 },
		func(e *ScreenEvidence) { e.ActionVote = "maybe" },
		func(e *ScreenEvidence) { e.Actor = "other_actor" },
		func(e *ScreenEvidence) { e.Features["list"] = false },
	} {
		e := replyEvidence()
		change(&e)
		if _, err := ReplayScreens([]ScreenEvidence{e}); err == nil {
			t.Errorf("accepted invalid input %+v", e)
		}
	}
}

func TestScreenPromiseNeedsAContinuationForRecovery(t *testing.T) {
	e := replyEvidence()
	e.Features = Signals{"from": true, "project": true}
	e.Intent = []string{"i", "will"}
	if !e.promise() || e.explicit(Screen{}).Action {
		t.Fatal("an incomplete phrase can trigger a check but cannot recover an action")
	}
	e.Intent = append(e.Intent, "send")
	got := e.explicit(Screen{})
	if !got.Action || !got.Protected || got.Review {
		t.Fatalf("unverified promise escaped private review: %+v", got)
	}
}

func TestScreenTwoWayHistoryRecoversWorkPrivately(t *testing.T) {
	e := replyEvidence()
	e.Features = Signals{"reply": true, "from": true, "s_meeting": true}
	e.History = Signals{"commerce": true}
	if e.history(Screen{}, Screen{}).Work {
		t.Fatal("one-sided traffic established a relationship")
	}
	e.History["two_way"] = true
	if got := e.history(Screen{}, Screen{}); got != (Screen{Work: true, Protected: true}) {
		t.Fatalf("recovered meeting %+v", got)
	}
}

func TestScreenCredentialStaysLocal(t *testing.T) {
	e := replyEvidence()
	e.Features["credential"] = true
	e.WorkVote, e.ActionVote = "", ""
	e.Confidence, e.ActionConfidence = 0, 0
	got, err := ReplayScreens([]ScreenEvidence{e})
	if err != nil || !got[0].Protected || got[0].Review {
		t.Fatalf("credential evidence: %+v %v", got, err)
	}
}
