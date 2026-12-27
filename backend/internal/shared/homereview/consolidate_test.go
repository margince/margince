// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"encoding/json"
	"testing"
)

func TestHomeRanksOneActionAcrossDealTaskAndMail(t *testing.T) {
	const offer = "0198f3a1-7c42-7e0b-9d51-000000000012"
	in := Input{Facts: []Fact{
		{ID: "deal", Kind: "deal", Record: "project", Entries: []Entry{{Record: offer, Head: "SENT", Text: "Price attached"}}},
		{ID: "quote", Kind: "task", SourceActivity: offer, Owner: "me", Record: "project", Obligation: true},
		{ID: "offer", Kind: "sent", Record: offer},
		{ID: "diagram", Kind: "task", Owner: "me", Record: "project", Obligation: true},
		{ID: "other", Kind: "task", Owner: "me", Record: "other", Obligation: true},
	}}
	r := taskReview(t, in)
	got, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[
 {"id":"f1","action":"act","why":"Ask Kai about pricing\nSent 10 Jun.","evidence":"r1"},
 {"id":"f2","action":"act","why":"Ask Kai about pricing\nUse the quote thread."},
 {"id":"f3","action":"act","why":"Ask Kai about pricing\nSent 10 Jun."},
 {"id":"f4","action":"act","why":"Send Mo the diagram"},
 {"id":"f5","action":"act","why":"Ask Kai about pricing"}
 ]}`))
	if err != nil || got.First != "quote" || len(got.Decisions) != 5 || got.Partial {
		t.Fatalf("lost priority or coverage: %+v, %v", got, err)
	}
	for _, d := range got.Decisions {
		if d.priority() != (d.ID == "quote" || d.ID == "diagram" || d.ID == "other") {
			t.Errorf("wrong action: %+v", d)
		}
		if d.ID == "deal" && (d.Why != "Sent 10 Jun." || d.Evidence != offer) {
			t.Errorf("lost cited context: %+v", d)
		}
	}
}

func TestAnUnrelatedCitationDoesNotLinkAnOffer(t *testing.T) {
	r := taskReview(t, Input{Facts: []Fact{
		{ID: "deal", Kind: "deal", Record: "order", Thread: "thread"},
		{ID: "offer", Kind: "sent", Record: "0198f3a1-7c42-7e0b-9d51-000000000012", Thread: "thread"},
	}})
	got, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[
 {"id":"f1","action":"act","why":"Ask Kai about pricing","evidence":"r1"},
 {"id":"f2","action":"act","why":"Ask Kai about pricing"}]}`))
	if err != nil || len(got.Decisions) != 2 || !got.Decisions[0].priority() || !got.Decisions[1].priority() {
		t.Fatalf("lost a separate request: %+v, %v", got, err)
	}
}

func TestAnsweredConditionalReminderStaysOpen(t *testing.T) {
	in := Input{Facts: []Fact{
		{ID: "callback", Kind: "task", Owner: "me", Record: "project", Obligation: true, Summary: "Call if there is no reply"},
		{ID: "deal", Kind: "deal", Record: "project", Entries: []Entry{{Record: "answer", Text: "I will call after the board meeting"}}},
	}}
	const answer = `{"first":"","decisions":[{"id":"f1","action":"skip","why":"Buyer replied and will call after the board meeting."},{"id":"f2","action":"routine","why":"Awaiting board meeting."}]}`
	got, err := taskReview(t, in).Accept(json.RawMessage(answer))
	if err != nil || len(got.Decisions) != 2 || got.Decisions[0].ID != "callback" || got.Decisions[0].Action != routineAction || got.Decisions[0].Why != "Buyer replied and will call after the board meeting." {
		t.Fatalf("reminder missing: %+v, %v", got, err)
	}
	in.Facts[1].Record = "unrelated"
	if _, err := taskReview(t, in).Accept(json.RawMessage(answer)); err == nil {
		t.Fatal("unrelated reply excused skipping a task")
	}
}

func TestSupportingNoteCanReferOnlyToItsOwnVisibleThread(t *testing.T) {
	in := Input{Facts: []Fact{{ID: "question", Kind: "email", Thread: "conversation", Obligation: true}, {ID: "sent", Kind: "sent", Thread: "conversation"}}}
	const answer = `{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Confirm the visit"},{"id":"f2","action":"routine","why":"Visit requested in f1."}]}`
	got, err := taskReview(t, in).Accept(json.RawMessage(answer))
	if err != nil || len(got.Decisions) != 2 || got.Decisions[1].Why != "Visit requested in this email thread." {
		t.Fatalf("unexpected brief: %+v, %v", got, err)
	}
	in.Facts[1].Thread = "elsewhere"
	if _, err := taskReview(t, in).Accept(json.RawMessage(answer)); err == nil {
		t.Fatal("accepted an unrelated source label")
	}
}

func TestColdOutreachWithoutADateStaysRoutine(t *testing.T) {
	in := Input{Facts: []Fact{{ID: "pitch", Kind: "lead", Owner: "me"}}}
	const answer = `{"first":"","decisions":[{"id":"f1","action":"wait","lead_intent":"prospect","why":"Cold outreach sent on 16 Jun."}]}`
	got, err := taskReview(t, in).Accept(json.RawMessage(answer))
	if err != nil || len(got.Decisions) != 1 || got.Decisions[0].Action != routineAction || got.Decisions[0].Review != "" {
		t.Fatalf("unexpected pause: %+v, %v", got, err)
	}
	in.Facts[0].WaitingUntil = "2026-06-25"
	if _, err := taskReview(t, in).Accept(json.RawMessage(answer)); err == nil {
		t.Fatal("discarded an explicit pause")
	}
}

func TestSupportingDealCanReferToItsTaskWithoutRepeatingTheAction(t *testing.T) {
	const answer = `{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send the certificate."},{"id":"f2","action":"routine","why":"The certificate is tracked in f1. Approval follows inspection."}]}`
	for _, record := range []string{"matching", "another"} {
		r := taskReview(t, Input{Facts: []Fact{{ID: "task", Kind: taskKind, Owner: "me", Record: record, Obligation: true}, {ID: "deal", Kind: dealKind, Record: "matching"}}})
		got, err := r.Accept(json.RawMessage(answer))
		if record == "another" {
			if err == nil {
				t.Fatal("accepted an unrelated reference")
			}
			continue
		}
		if err != nil || got.First != "task" || len(got.Decisions) != 2 || got.Decisions[1].Why != "The certificate is tracked in the linked task. Approval follows inspection." || got.Decisions[1].priority() {
			t.Fatalf("lost context: %+v %v", got, err)
		}
	}
}

func TestMatchingHeadlinesRequireThePrimaryDealCitationToSuppressWork(t *testing.T) {
	const quote = "0198f3a1-7c42-7e0b-9d51-000000000012"
	const approval = "0198f3a1-7c42-7e0b-9d51-000000000013"
	for _, test := range []struct {
		citation string
		distinct bool
	}{{"r2", true}, {"r1", false}, {"r2, r1", false}} {
		r := taskReview(t, Input{Facts: []Fact{
			{ID: "task", Record: "order", Kind: taskKind, Owner: "me", Obligation: true},
			{ID: "deal", Record: "order", Kind: dealKind, Entries: []Entry{{Record: quote}, {Record: approval}}},
		}})
		raw := json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call Ana\nThe promised call is due.","evidence":"` + test.citation + `"},{"id":"f2","action":"act","why":"Call Ana\nConfirm the quote.","evidence":"r1, r2"}]}`)
		out, err := r.Accept(raw)
		if err != nil || len(out.Decisions) != 2 || out.Decisions[1].priority() != test.distinct || out.Decisions[0].Evidence != "" {
			t.Fatalf("citation %s: %+v %v", test.citation, out, err)
		}
	}
}

func TestTaskCitationMatchesEvenWhenTheTaskAlsoHasAnOrigin(t *testing.T) {
	const id = "0198f3a1-7c42-7e0b-9d51-000000000012"
	r := taskReview(t, Input{Facts: []Fact{{ID: "activity:" + id, Record: "order", SourceActivity: "email", Owner: "me", Kind: taskKind, Obligation: true}, {ID: "order", Record: "order", Kind: dealKind, Entries: []Entry{{Record: id}}}}})
	out, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send the quote\nThe buyer asked."},{"id":"f2","action":"act","why":"Send the quote\nPricing is ready.","evidence":"r1"}]}`))
	if err != nil || len(out.Decisions) != 2 || out.Decisions[1].priority() {
		t.Fatalf("task repeated: %+v %v", out, err)
	}
}

func TestHomeLinksOnlyVisibleWorkToItsRecord(t *testing.T) {
	const mail = "0198f3a1-7c42-7e0b-9d51-000000000012"
	r := taskReview(t, Input{Facts: []Fact{
		{ID: "deal", Kind: dealKind, Record: "order", Entries: []Entry{{Record: mail}}},
		{ID: "call", Kind: taskKind, Record: "order", SourceActivity: mail},
		{ID: "message", Kind: "email", Record: mail},
		{ID: "other", Kind: taskKind, Record: "elsewhere"},
	}})
	var prompt struct{ LinkedWork map[string][]string }
	if err := json.Unmarshal([]byte(r.Evidence), &prompt); err != nil {
		t.Fatal(err)
	}
	linked := prompt.LinkedWork["f1"]
	if len(prompt.LinkedWork) != 1 || len(linked) != 2 || linked[0] != "f2" || linked[1] != "f3" {
		t.Fatal(prompt.LinkedWork)
	}
}

func TestLinkedTaskAsGermanSubject(t *testing.T) {
	r := taskReview(t, Input{Language: "de", Facts: []Fact{{ID: "task", Record: "deal", Kind: taskKind}, {ID: "deal", Record: "deal", Kind: dealKind}}})
	got := r.supportingNote(Decision{Action: routineAction, Why: "f1 ist noch offen."}, r.facts["deal"])
	const ambiguous = "Damit ist f1 erledigt."
	if r.supportingNote(Decision{Action: routineAction, Why: ambiguous}, r.facts["deal"]) != ambiguous {
		t.Fatal("an ambiguous reference must go through validation")
	}
	if got != "Die verknüpfte Aufgabe ist noch offen." {
		t.Fatal(got)
	}
}
