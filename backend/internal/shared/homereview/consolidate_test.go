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
