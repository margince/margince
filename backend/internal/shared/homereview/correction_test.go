// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestHomeFitsAnExplanationBeforeSpendingAnotherTurn(t *testing.T) {
	t.Parallel()
	r := taskReview(t, Input{Facts: []Fact{{ID: "lead:case", Kind: leadKind, HistoryOnly: true}}})
	const next = "Hỏi người phụ trách trước khi liên hệ."
	for _, tc := range []struct{ happened, why, step string }{
		{"We met.", strings.Repeat("ü", 380), next},
		{strings.Repeat("Á", 450), "They asked about delivery.", next},
		{"Met in May.", "The event ended.", ""},
		{"", "They asked about delivery.", next},
		{"They asked.", "Short answer.", strings.Repeat("a", 401)},
	} {
		raw := fmt.Sprintf(`{"first":"","decisions":[{"id":"f1","action":"act","why":%q,"what_happened":%q,"next_step":%q}]}`, tc.why, tc.happened, tc.step)
		var draft Draft
		final, err := draft.Submit(r, json.RawMessage(raw))
		if err != nil {
			t.Fatal(err)
		}
		out, err := r.Accept(final)
		if err != nil || len(out.Decisions) != 1 {
			t.Fatalf("lost advice: %v", err)
		}
		got := out.Decisions[0]
		if got.Action != routineAction || got.SuggestDeal || utf8.RuneCountInString(got.LeadReason()) > longestReason {
			t.Fatalf("unsafe history: %+v", got)
		}
		if len(tc.step) <= longestReason && got.NextStep != tc.step {
			t.Errorf("step changed: %q", got.NextStep)
		}
		events := draft.Events(nil, "")
		if len(events) == 0 || events[0].Outcome != "repaired" || events[0].FactNumber != 1 {
			t.Fatalf("repairs: %+v", events)
		}
	}
}

func TestOnlyRefusedDecisionsCanBeRewritten(t *testing.T) {
	t.Parallel()
	r := taskReview(t, Input{Facts: []Fact{{ID: "promise", Kind: taskKind, Obligation: true}, {ID: "check", Kind: taskKind, Obligation: true}, {ID: "quote", Kind: dealKind}}})
	const initial = `{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send the signed order."},{"id":"f2","action":"skip","why":"confidential"}]}`
	var draft Draft
	_, err := draft.Submit(r, json.RawMessage(initial))
	if err == nil || !strings.Contains(err.Error(), "f2:") || !strings.Contains(err.Error(), "f3:") || strings.Contains(draft.Correction(), "confidential") {
		t.Fatalf("feedback: %v", err)
	}
	events := draft.Events(err, "requested")
	if len(events) != 2 || events[0].Rule != "obligation" || events[1].Rule != "missing" || events[1].Kind != dealKind {
		t.Fatalf("checks: %+v", events)
	}
	const patch = `{"first":"f1","decisions":[{"id":"f3","action":"routine","why":"Quote received."},{"id":"f2","action":"check","why":"Check readiness."}]}`
	for _, bad := range []string{
		strings.Replace(patch, "f1", "f2", 1),
		strings.Replace(patch, "f3", "f1", 1),
		strings.Replace(patch, "f3", "f2", 1),
		strings.Replace(patch, "f3", "private", 1),
		strings.Replace(patch, "[", `[{"id":"f1","action":"skip","why":"No."},`, 1),
	} {
		if _, err := draft.Submit(r, json.RawMessage(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	final, err := draft.Submit(r, json.RawMessage(patch))
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Accept(final)
	if err != nil || len(r.LeftOut(result)) != 0 || len(result.Decisions) != 3 || result.First != "promise" || result.Decisions[0].Why != "Send the signed order." || result.Decisions[1].ID != "check" {
		t.Fatalf("merged: %+v %v", result, err)
	}
	if events := draft.Events(nil, ""); len(events) != 2 || events[0].Outcome != "corrected" {
		t.Fatalf("missing correction: %+v", events)
	}
}

func TestARepairedLeadingRowCannotHideALaterUrgentPromise(t *testing.T) {
	t.Parallel()
	r := taskReview(t, Input{Facts: []Fact{{ID: "routine", Kind: taskKind, Obligation: true}, {ID: "urgent", Kind: taskKind, Obligation: true}}})
	const initial = `{"first":"f2","decisions":[{"id":"f1","action":"skip","why":"Do not show."},{"id":"f2","action":"act","why":"Send the signed offer."}]}`
	var draft Draft
	if _, err := draft.Submit(r, json.RawMessage(initial)); err == nil {
		t.Fatal("skipped an obligation")
	}
	fixed, err := draft.Submit(r, json.RawMessage(`{"first":"f2","decisions":[{"id":"f1","action":"routine","why":"Read the note."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Accept(fixed)
	if err != nil || out.First != "urgent" || len(out.Decisions) != 2 || out.Decisions[0].Why != "Send the signed offer." || out.Decisions[1].Action != routineAction {
		t.Fatalf("review %+v %v", out, err)
	}
}

func TestAReadableCorrectionSurvivesAnOmittedOne(t *testing.T) {
	t.Parallel()
	r := taskReview(t, Input{Facts: []Fact{{ID: "missing", Kind: dealKind}, {ID: "promise", Kind: taskKind, Obligation: true}, {ID: "quote", Kind: dealKind}}})
	var draft Draft
	if _, err := draft.Submit(r, json.RawMessage(`{"first":"f2","decisions":[{"id":"f1","action":"skip","why":""},{"id":"f2","action":"act","why":"Send the offer."}]}`)); err == nil {
		t.Fatal("accepted missing deals")
	}
	if _, err := draft.Submit(r, json.RawMessage(`{"first":"f2","decisions":[{"id":"f3","action":"routine","why":"Buyer confirmed."}]}`)); err == nil {
		t.Fatal("accepted incomplete correction")
	}
	out, ok := draft.Retain(r)
	if !ok || !out.Partial || out.First != "promise" || len(out.Decisions) != 3 || out.Decisions[2].Why != "Buyer confirmed." || out.DealEvidence["missing"] != "" {
		t.Fatalf("lost advice %+v", out)
	}
	for _, row := range out.Decisions {
		if row.PriorityOnly != (row.ID == "missing") {
			t.Fatalf("wrong provenance %+v", row)
		}
	}
}
