// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestOnlyCurrentEvidenceCanAppearInAnUpdate(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	const record = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00"
	prior := Result{
		At: now, Next: now.Add(time.Hour), Reader: "rep", Revision: "1", Day: "2026-06-17", UsedTools: true,
		Decisions: []Decision{{ID: "lost", Why: "private offer"}, {ID: "open", Why: "private conversation"}},
	}
	in := Input{Reader: "rep", Revision: "1", Day: prior.Day, Prior: &prior, Facts: []Fact{{ID: "open", Kind: "deal", Summary: "Buyer asked for time", Record: record, WaitingUntil: "2026-06-19"}}}
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if in.Unchanged(now, nil) || strings.Contains(review.Evidence, "private") || strings.Contains(review.Evidence, record) || !strings.Contains(review.Evidence, `"PriorOrder":["f1"]`) {
		t.Fatal(review.Evidence)
	}
	for _, bad := range []string{
		`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Call again.","review":""}]}`,
		`{"first":"f1","decisions":[{"id":"f1","action":"wait","why":"Buyer requested Friday.","review":"2026-06-19"}]}`,
		`{"first":"","decisions":[{"id":"f1","action":"wait","why":"See r1.","review":"2026-06-19"}]}`,
		`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Wait.","review":"2026-06-20"}]}`,
		`{"first":"","decisions":[{"id":"f2","action":"wait","why":"Wait.","review":"2026-06-19"}]}`,
	} {
		if out, err := review.Accept(json.RawMessage(bad)); err == nil || !out.Partial {
			t.Fatalf("accepted %s", bad)
		}
	}
	wait := json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Buyer requested Friday.","review":"2026-06-19"}]}`)
	if out, err := review.Accept(wait); err != nil || out.Partial || out.First != "" {
		t.Fatalf("pause: %+v %v", out, err)
	}
	in.Facts[0].Obligation = true
	in.Facts[0].Due = in.Day
	conflict, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conflict.Accept(wait); err == nil {
		t.Fatal("the pause concealed an earlier deadline")
	}
}

func TestAReaderCannotPromoteAnUnseenOrRepeatedItem(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	r, err := Prepare(Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Facts: []Fact{{ID: "one"}, {ID: "two"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"first":"f2","decisions":[{"id":"f1","action":"act","why":"Review scope.","review":""}]}`,
		`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Routine.","review":""},{"id":"f1","action":"act","why":"Again.","review":""}]}`,
	} {
		if out, err := r.Accept(json.RawMessage(bad)); err == nil || len(out.Unassessed) != 2 {
			t.Fatal(bad)
		}
	}
	out, err := r.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || !out.Partial || len(out.Unassessed) != 2 {
		t.Fatalf("missing coverage: %+v %v", out, err)
	}
}

func TestEveryOpenDealNeedsAdviceEvenWhenNothingIsUrgent(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	review, err := Prepare(Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Facts: []Fact{
		{ID: "own", Kind: "deal", Owner: "me", Summary: "Buyer asked for pricing."},
		{ID: "other", Kind: "deal", Owner: "colleague Sam", ReaderRole: "account_owner", Summary: "12 June Sam sent prices."},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"skip", "unknown"} {
		if out, err := review.Accept(json.RawMessage(`{"first":"f2","decisions":[{"id":"f2","action":"check","why":"Ask Sam about pricing.","review":""},{"id":"f1","action":"` + action + `","why":"No news.","review":""}]}`)); err != nil || !out.Partial || out.First != "other" || len(out.Decisions) != 1 || len(out.Unassessed) != 1 || !review.input.CanPublish(out) {
			t.Fatalf("%s lost the rest of the review: %+v %v", action, out, err)
		}
		out, err := review.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send pricing.","review":""},{"id":"f2","action":"` + action + `","why":"No news.","review":""}]}`))
		if err != nil || !out.Partial || out.First != "own" || len(out.Decisions) != 1 {
			t.Fatalf("missing account brief disguised as complete: %+v %v", out, err)
		}
	}
	result, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Check which price the buyer received before calling.","review":""},{"id":"f2","action":"routine","why":"Sam sent prices on 12 June. Watch for a pricing decision.","review":""}]}`))
	if err != nil || result.Partial || result.First != "" || len(result.Decisions) != 2 || result.Decisions[0].Why == "" || !strings.Contains(result.Decisions[1].Why, "12 June") {
		t.Fatalf("routine advice: %+v %v", result, err)
	}
}

func TestReadProofIgnoresOnlyRequestMetadata(t *testing.T) {
	const original = `{"schema_version":"1","trace_id":"first","freshness":{"last_synced_at":"yesterday","authoritative":true},"warnings":[],"data":{"trace_id":"record","status":"open"}}`
	changed := strings.NewReplacer("first", "next", "yesterday", "today").Replace(original)
	if stableObservation([]byte(original)) != stableObservation([]byte(changed)) {
		t.Fatal("request metadata changed the record")
	}
	for _, pair := range [][2]string{{"open", "closed"}, {"true", "false"}, {"[]", `["limited"]`}, {"record", "private"}} {
		if stableObservation([]byte(original)) == stableObservation([]byte(strings.ReplaceAll(changed, pair[0], pair[1]))) {
			t.Errorf("missed a change to %s", pair[0])
		}
	}
}

func TestOnlyChangedLeadsReachTheModel(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "reader", Day: "2026-06-15", Revision: "first", Language: "en", Facts: []Fact{
		{Kind: "lead", ID: "lead:a", Summary: "Buyer asked for dates. We answered."},
		{Kind: "lead", ID: "lead:b", Summary: "Partner pitch."},
	}}
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	prior, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Check for the buyer's reply.","review":"2026-06-17"},{"id":"f2","action":"skip","why":"Partner pitch.","review":""}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &prior
	in.Day = "2026-06-16"
	in.Revision = "second"
	again, err := Prepare(in, now.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if again.NeedsModel() || strings.Contains(again.Evidence, "Buyer") || strings.Contains(again.Evidence, "Partner") {
		t.Fatal(again.Evidence)
	}
	prior, err = again.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(prior.Decisions) != 2 || prior.Partial || prior.First != "" {
		t.Fatalf("lost assessment: %+v %v", prior, err)
	}
	in.Day = "2026-06-17"
	in.Facts[1].Summary = "New request."
	next, err := Prepare(in, now.AddDate(0, 0, 2))
	if err != nil {
		t.Fatal(err)
	}
	if !next.NeedsModel() || !strings.Contains(next.Evidence, "New request.") || strings.Contains(next.Evidence, "Buyer") {
		t.Fatal(next.Evidence)
	}
	out, err := next.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Read new request.","review":""}]}`))
	if err != nil || len(out.Decisions) != 2 || out.Decisions[0].ID != "lead:b" || out.First != "lead:a" || out.Decisions[1].Action != "check" {
		t.Fatalf("wrong date or lead: %+v %v", out, err)
	}
	in.Reader = "other"
	other, err := Prepare(in, now.AddDate(0, 0, 2))
	if err != nil || !strings.Contains(other.Evidence, "Buyer") {
		t.Fatalf("advice crossed readers %v", err)
	}
}

func TestLeadRechecksOnlyWhenCrossingDeadlineOrChangingPolicy(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "reader", Day: "2026-06-15", Revision: "a", Policy: "initial", Facts: []Fact{{Kind: "lead", ID: "lead:a", Summary: "Visitor asks for a call", Due: "2026-06-15T11:00:00Z"}}}
	initial, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	out, err := initial.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Review next week.","review":"2026-06-22"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &out
	for _, tc := range []struct {
		delta  time.Duration
		policy string
		want   bool
	}{{time.Minute, "initial", false}, {time.Hour, "initial", true}, {time.Minute, "new", true}} {
		in.Policy = tc.policy
		r, err := Prepare(in, now.Add(tc.delta))
		if err != nil || r.NeedsModel() != tc.want {
			t.Fatalf("review %+v: %v", tc, err)
		}
	}
}

// A later review the same day names each fact, record and thread as the one
// before did. Two transcripts then read side by side. The next day starts at 1.
func TestADayKeepsEachLabelAcrossReviews(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	const dealRecord, mailRecord = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d01", "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d02"
	deal := Fact{ID: "deal:" + dealRecord, Kind: "deal", Owner: "me", Record: dealRecord, Summary: "Your deal", Thread: "<a@example.test>"}
	mail := Fact{ID: "sent:" + mailRecord, Kind: "sent", Owner: "me", Record: mailRecord, Summary: "sent by me", Thread: "<b@example.test>"}
	task := Fact{ID: "activity:task", Kind: "task", Owner: "me", Summary: "Send the confirmation", Record: dealRecord}
	morning, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{deal, mail}}, now)
	if err != nil {
		t.Fatal(err)
	}
	prior := morning.Empty()
	later, err := Prepare(Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Prior: &prior, Facts: []Fact{task, deal, mail}}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"id":"f1","kind":"deal","record":"r1"`, `"thread":"t1"`, `"id":"f2","kind":"sent","record":"r2"`, `"thread":"t2"`, `"id":"f3","kind":"task","record":"r1"`} {
		if !strings.Contains(later.Evidence, want) {
			t.Errorf("the later review lacks %s: %s", want, later.Evidence)
		}
	}
	if strings.Contains(later.Evidence, "example.test") {
		t.Errorf("a raw thread id reached the model: %s", later.Evidence)
	}
	tomorrow, err := Prepare(Input{Reader: "rep", Revision: "3", Day: "2026-06-18", Prior: &prior, Facts: []Fact{task}}, now.AddDate(0, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tomorrow.Evidence, `"id":"f1","kind":"task"`) {
		t.Errorf("a new day kept yesterday's numbering: %s", tomorrow.Evidence)
	}
}

// A day too full for one turn is reviewed in part. Obligations stay, work a
// colleague holds goes before the reader's own, and the result says partial.
func TestAFullDayIsReviewedInPartAndKeepsEveryObligation(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	long := strings.Repeat("A long exchange about the rollout plan. ", 25)
	facts := []Fact{{ID: "lead:owed", Kind: "lead", Owner: "me", Due: "2026-06-17T12:00:00Z", Summary: "Enquiry owed a first reply"}}
	for i := range 120 {
		facts = append(facts,
			Fact{ID: fmt.Sprintf("task:%d", i), Kind: "task", Owner: "me", Obligation: true, Summary: "Send the order confirmation"},
			Fact{ID: fmt.Sprintf("colleague:%d", i), Kind: "deal", Owner: "colleague Sam", Summary: long},
			Fact{ID: fmt.Sprintf("own:%d", i), Kind: "deal", Owner: "me", Summary: long},
		)
	}
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Evidence) > EvidenceLimit+1024 {
		t.Errorf("the evidence is %d bytes, over the %d limit", len(review.Evidence), EvidenceLimit)
	}
	if got := strings.Count(review.Evidence, "Send the order confirmation"); got != 120 {
		t.Errorf("%d of 120 obligations reached the model", got)
	}
	if strings.Contains(review.Evidence, "colleague Sam") {
		t.Error("a colleague's deal stayed while the reader's own deals were dropped")
	}
	if !strings.Contains(review.Evidence, "Enquiry owed a first reply") {
		t.Error("an enquiry that waits for our first reply was dropped before quiet deals")
	}
	if !strings.Contains(review.Evidence, `"owner":"me","obligation":true`) || !strings.Contains(review.Evidence, `"kind":"deal"`) {
		t.Errorf("the reader's own deals were all dropped though room was left: %.300s", review.Evidence)
	}
	if !strings.HasSuffix(review.Evidence, `"Partial":true}`) || len(review.Empty().Unassessed) >= len(facts) {
		t.Errorf("a review that left facts out must tell the model it is partial and track only what it sent")
	}
}

// A label kept from an earlier review names nothing this one showed, so a
// reply that cites it is refused.
func TestALabelKeptFromEarlierTodayCannotBeCitedWhenItsFactIsGone(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	prior := Result{Reader: "rep", Day: "2026-06-17", Labels: Labels{Facts: map[string]string{"deal:gone": "f1", "deal:here": "f2"}}}
	review, err := Prepare(Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Prior: &prior, Facts: []Fact{{ID: "deal:here", Kind: "deal", Owner: "colleague Sam", Summary: "Quiet"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.Evidence, `"id":"f2"`) {
		t.Fatalf("the kept label was not reused: %s", review.Evidence)
	}
	cited := json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"","review":""},{"id":"f2","action":"skip","why":"","review":""}]}`)
	if _, err := review.Accept(cited); err == nil {
		t.Fatal("a reply cited a fact this review never showed")
	}
	if got := review.Empty().Labels.Facts["deal:gone"]; got != "f1" {
		t.Errorf("the day lost a label its fact may need again: %q", got)
	}
}

func TestMissingDealBriefCannotEraseAPromiseOrReplaceThePortfolio(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	in := Input{Reader: "rep", Revision: "2", Day: "2026-06-17", Facts: []Fact{
		{ID: "task", Kind: "task", Record: "shared", Obligation: true, Due: "2026-06-17"},
		{ID: "other", Kind: "deal", Record: "shared", Owner: "colleague"},
	}}
	const promise = `{"id":"f1","action":"act","why":"Send the promised diagram.","review":""}`
	const blank = `{"id":"f2","action":"routine","why":" ","review":""}`
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, decisions := range []string{promise, promise + "," + blank} {
		out, err := review.Accept(json.RawMessage(`{"first":"f1","decisions":[` + decisions + `]}`))
		if err != nil || !in.CanPublish(out) || !out.Partial || out.First != "task" || len(out.Unassessed) != 1 || out.Unassessed[0] != "other" {
			t.Fatalf("lost promise: %+v %v", out, err)
		}
	}
	if _, err := review.Accept(json.RawMessage(`{"first":"","decisions":[` + blank + `]}`)); err == nil {
		t.Fatal("missing promise was accepted")
	}
	in.Facts = append(in.Facts, Fact{ID: "quiet", Kind: "deal"})
	review, err = Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	out, err := review.Accept(json.RawMessage(`{"first":"f1","decisions":[` + promise + `]}`))
	if err != nil || in.CanPublish(out) {
		t.Fatalf("lost portfolio: %+v %v", out, err)
	}
}

// A day that fits once its messages are shorter keeps every fact, a colleague's
// deal included, and is not partial. A message filed on two deals shows once.
func TestAFullDayShortensItsMessagesBeforeDroppingAFact(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	words := strings.Repeat("The buyer asks about the rollout plan and its timing. ", 15)
	var facts []Fact
	for i := range 20 {
		var entries []Entry
		for j := range 3 {
			entries = append(entries, Entry{Record: fmt.Sprintf("mail-%d-%d", i, j), Head: "SENT 2026-06-16, email by you", Text: words},
				Entry{Record: fmt.Sprintf("reply-%d-%d", i, j), Head: "RECEIVED 2026-06-16, email by Ana", Text: words, Keep: true})
		}
		facts = append(facts, Fact{ID: fmt.Sprintf("deal:%d", i), Kind: "deal", Owner: "colleague Sam", Summary: "Rollout", Entries: entries})
	}
	shared := Entry{Record: "shared-mail", Head: "RECEIVED 2026-06-16, email by Ana", Text: "Please send both quotes.", Keep: true}
	facts[0].Entries = append(facts[0].Entries, shared)
	facts[1].Entries = append(facts[1].Entries, shared)
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Evidence) > EvidenceLimit+1024 || strings.Contains(review.Evidence, `"Partial":true`) || len(review.Empty().Unassessed) != len(facts) {
		t.Fatalf("a day that fits shorter was cut: %d bytes", len(review.Evidence))
	}
	if strings.Count(review.Evidence, "Please send both quotes.") != 1 || !strings.Contains(review.Evidence, "[text is above]") {
		t.Error("a message filed on two deals was not shown once")
	}
	if strings.Contains(review.Evidence, `"keep"`) || !strings.Contains(review.Evidence, "…") {
		t.Error("the messages were not shortened, or the shortening hint reached the model")
	}
}

// A fact dropped from a full day must not take with it the text a later copy
// of the same message points back to.
func TestAMessageKeepsItsTextWhenTheFactShowingItFirstIsDropped(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	words := strings.Repeat("The buyer asks about the rollout plan and its timing. ", 15)
	shared := Entry{Record: "shared-mail", Head: "RECEIVED 2026-06-16, email by Ana", Text: "Please send both quotes.", Keep: true}
	facts := []Fact{{ID: "lead:first", Kind: "lead", Owner: "me", Summary: "Enquiry", Entries: []Entry{shared}}}
	for i := range 70 {
		var entries []Entry
		for j := range 6 {
			entries = append(entries, Entry{Record: fmt.Sprintf("mail-%d-%d", i, j), Head: "RECEIVED", Text: words, Keep: true})
		}
		facts = append(facts, Fact{ID: fmt.Sprintf("task:%d", i), Kind: "task", Owner: "me", Obligation: true, Summary: "Reply", Entries: entries})
	}
	facts[len(facts)-1].Entries = append(facts[len(facts)-1].Entries, shared)
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(review.Evidence, "Enquiry") {
		t.Fatal("the lead was kept, so this day does not test a drop")
	}
	if !strings.Contains(review.Evidence, "Please send both quotes.") || strings.Contains(review.Evidence, "[text is above]") {
		t.Error("the kept copy points back to text that was dropped")
	}
}

// The request of an unanswered mail can stand in its middle. So a light day
// reads the whole mail, once, in the fact of its own.
func TestARequestInsideAnOpenMailStaysReadable(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	report := strings.Repeat("The hall is painted and the floor is dry. ", 25)
	mail := report + "Please return the signed contract by noon. " + report
	facts := []Fact{
		{ID: "deal:a", Kind: "deal", Owner: "me", Summary: "Hall", Record: "deal-a", Entries: []Entry{{Record: "mail-1", Head: "RECEIVED", Text: mail, Keep: true}}},
		{ID: "mail:1", Kind: "email", Owner: "me", Summary: "Weekly report", Record: "mail-1", Entries: []Entry{{Record: "mail-1", Head: "RECEIVED", Text: mail, Open: true}}},
	}
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(review.Evidence, "signed contract by noon") != 1 || !strings.Contains(review.Evidence, "[text is in its own fact]") || strings.Contains(review.Evidence, `"open"`) {
		t.Fatalf("evidence = %s", review.Evidence)
	}
}

// A full day can drop a mail's own fact. The deal's copy then carries the text
// instead of pointing to a fact that is not there.
func TestADroppedMailLeavesItsTextOnTheDeal(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	words := strings.Repeat("The buyer asks about the rollout plan and its timing. ", 15)
	facts := []Fact{{ID: "deal:a", Kind: "deal", Owner: "me", Obligation: true, Summary: "Hall", Record: "deal-a", Entries: []Entry{{Record: "mail-1", Head: "SENT", Text: "Our offer for the hall."}}}}
	for i := range 70 {
		var entries []Entry
		for j := range 6 {
			entries = append(entries, Entry{Record: fmt.Sprintf("mail-%d-%d", i, j), Head: "RECEIVED", Text: words, Keep: true})
		}
		facts = append(facts, Fact{ID: fmt.Sprintf("task:%d", i), Kind: "task", Owner: "me", Obligation: true, Summary: "Reply", Entries: entries})
	}
	facts = append(facts, Fact{ID: "sent:1", Kind: "sent", Owner: "me", Summary: "Follow-up", Record: "mail-1", Entries: []Entry{{Record: "mail-1", Head: "SENT", Text: "Our offer for the hall."}}})
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(review.Evidence, "Follow-up") {
		t.Fatal("the sent mail was kept, so this day does not test a drop")
	}
	if !strings.Contains(review.Evidence, "Our offer for the hall.") || strings.Contains(review.Evidence, "own fact") {
		t.Error("the deal points to a fact that was dropped")
	}
	light, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{facts[0], facts[len(facts)-1]}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(light.Evidence, "Our offer for the hall.") != 1 || !strings.Contains(light.Evidence, "[text is in its own fact]") {
		t.Error("while the mail keeps its own fact, the deal must point to it instead of repeating the text")
	}
}

// A task names the work and its deal holds the terms. A full day that drops deals
// keeps that one.
func TestAFullDayKeepsTheDealBehindAnObligation(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	words := strings.Repeat("The rollout plan and its timing. ", 12)
	facts := []Fact{{ID: "task:1", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the signed order", Record: "task-1"}}
	for i := range 300 {
		facts = append(facts, Fact{ID: fmt.Sprintf("deal:%d", i), Kind: "deal", Owner: "me", Summary: "Quiet. " + words})
	}
	facts = append(facts, Fact{ID: "deal:behind", Kind: "deal", Owner: "me", Summary: "The price holds until July.", Entries: []Entry{{Record: "task-1", Head: "TASK", Text: "Send the signed order"}, {Record: "offer", Head: "SENT", Text: "Our offer for the whole hall with its controls is attached. The rebate ends on 30 June. Please read every page."}}})
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.Evidence, `"Partial":true`) || !strings.Contains(review.Evidence, "price holds until July") || !strings.Contains(review.Evidence, "rebate ends on 30 June") {
		t.Fatalf("the deal behind the task or its terms were dropped: %d bytes", len(review.Evidence))
	}
}

// A day of nothing but long open mails has no calm fact to drop.
func TestADayOfLongOpenMailsIsStillReviewed(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	var facts []Fact
	for i := range 60 {
		id := fmt.Sprintf("mail-%d", i)
		facts = append(facts, Fact{ID: id, Kind: "email", Owner: "me", Obligation: true, Summary: "Question", Record: id, Entries: []Entry{{Record: id, Head: "RECEIVED", Text: strings.Repeat("A long question. ", 180), Open: true}}})
	}
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Evidence) > EvidenceLimit || strings.Contains(review.Evidence, `"Partial":true`) {
		t.Fatalf("60 open mails gave %d bytes, or lost one", len(review.Evidence))
	}
}

// A full day shortens what is old in a history before what is new in it.
func TestAFullDayShortensOldEntriesBeforeTheNewest(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	words := strings.Repeat("We talk about the rollout plan and its timing. ", 10)
	var facts []Fact
	for i := range 60 {
		var entries []Entry
		for j := range 4 {
			entries = append(entries, Entry{Record: fmt.Sprintf("mail-%d-%d", i, j), Head: "SENT", Text: fmt.Sprintf("%s Mark %d. %s", words[:200], j, words[:200])})
		}
		facts = append(facts, Fact{ID: fmt.Sprintf("deal:%d", i), Kind: "deal", Owner: "me", Summary: "Rollout", Entries: entries})
	}
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(review.Evidence, "Mark 0."); got != len(facts) || strings.Contains(review.Evidence, "Mark 3.") || strings.Contains(review.Evidence, `"Partial":true`) {
		t.Fatalf("%d of %d newest messages are whole in %d bytes", got, len(facts), len(review.Evidence))
	}
}

// Refusing one long reason would cost the seller the whole day's review. So it
// is kept, and only a very long one is cut.
func TestALongReasonDoesNotCostTheDay(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	for length, want := range map[int]int{240: 240, 290: 290, 900: longestReason + 1} {
		review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{{ID: "deal:1", Kind: "deal", Owner: "me", Summary: "Rollout"}}}, now)
		if err != nil {
			t.Fatal(err)
		}
		out, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"` + strings.Repeat("é", length) + `","review":""}]}`))
		if err != nil || len(out.Decisions) != 1 || utf8.RuneCountInString(out.Decisions[0].Why) != want {
			t.Fatalf("a reason of %d runes: %v, %+v", length, err, out.Decisions)
		}
	}
}

// A reviewer often covers a mail that asks for nothing in its deal's brief.
// That must not cost the seller the day, nor make the review partial. A mail
// not judged yet, a task or a lead left out still does.
func TestAMailThatAsksForNothingMayBeLeftToItsDeal(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	brief := json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"The board decides on 26 June.","review":""}]}`)
	for _, c := range []struct {
		name      string
		other     Fact
		published bool
	}{
		{"judged calm mail", Fact{Kind: "email", AsksNothing: true}, true},
		{"our sent mail", Fact{Kind: "sent"}, true},
		{"mail not judged yet", Fact{Kind: "email"}, false},
		{"owed mail", Fact{Kind: "email", Obligation: true}, false},
		{"lead", Fact{Kind: "lead"}, false},
		{"task", Fact{Kind: "task", Obligation: true}, false},
	} {
		c.other.ID = "other"
		in := Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{{ID: "deal:1", Kind: "deal", Summary: "Cold store"}, c.other}}
		review, err := Prepare(in, now)
		if err != nil {
			t.Fatal(err)
		}
		out, err := review.Accept(brief)
		if published := err == nil && in.CanPublish(out); published != c.published {
			t.Errorf("%s: published is %v, %v", c.name, published, err)
		}
		if c.published && out.Partial {
			t.Errorf("%s: the review is partial, so no later trigger can reuse it", c.name)
		}
	}
}

// Leads past the import slots are dropped, but not one that waits for us.
func TestADatedLeadKeepsItsPlaceBehindManyQuietOnes(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	var facts []Fact
	for i := range 40 {
		facts = append(facts, Fact{ID: fmt.Sprintf("lead:%d", i), Kind: "lead", Owner: "me", Summary: "Quiet enquiry"})
	}
	facts = append(facts, Fact{ID: "lead:owed", Kind: "lead", Owner: "me", Due: "2026-06-17T12:00:00Z", Summary: "Waits for our first reply"})
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(review.Evidence, "Waits for our first reply") {
		t.Error("the dated lead was dropped with the quiet ones")
	}
}

// The evidence is measured as JSON writes it, so text full of quotes and HTML
// characters cannot push a full day past the limit.
func TestEscapedTextStillFitsTheEvidenceLimit(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	var facts []Fact
	for i := range 300 {
		facts = append(facts, Fact{
			ID: fmt.Sprintf("mail:%d", i), Kind: "email", Owner: "me", Summary: "Q&A",
			Entries: []Entry{{Record: fmt.Sprintf("m%d", i), Head: "RECEIVED", Text: strings.Repeat(`Q&A: <b>yes</b> "ok" `, 20)}},
		})
	}
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: facts}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Evidence) > EvidenceLimit+1024 {
		t.Errorf("the evidence is %d bytes, over the %d limit", len(review.Evidence), EvidenceLimit)
	}
}

// "Wait until the 23rd" on the reader's own task means it is calm, not gone.
func TestAWaitOnTheReadersOwnTaskKeepsItInSight(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{{ID: "task:1", Kind: "task", Obligation: true, Due: "2026-06-23"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	out, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","why":"Pack two tablets.","review":"2026-06-23"}]}`))
	if err != nil || out.Decisions[0].Action != "routine" || out.Decisions[0].Review != "2026-06-23" {
		t.Fatalf("%v %+v", err, out.Decisions)
	}
}

// The seller reads a reason as written, so a thread's label has no place in it.
func TestAReasonNamingAThreadLabelIsRefused(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	mail := Fact{ID: "sent:mail", Kind: "sent", Owner: "me", Summary: "sent by me", Thread: "<a@example.test>"}
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{mail}}, now)
	if err != nil {
		t.Fatal(err)
	}
	named := `{"first":"","decisions":[{"id":"f1","action":"routine","why":"Review t1 with Anna.","review":""}]}`
	if _, err := review.Accept(json.RawMessage(named)); err == nil {
		t.Fatal("a reason naming t1 was accepted")
	}
	plain := `{"first":"","decisions":[{"id":"f1","action":"routine","why":"Review the thread with Anna.","review":""}]}`
	if _, err := review.Accept(json.RawMessage(plain)); err != nil {
		t.Fatalf("a plain reason was refused: %v", err)
	}
}

func TestDealEvidenceMustComeFromThatDealsVisibleEntries(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	const task = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d00"
	const other = "0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d01"
	in := Input{Reader: "rep", Revision: "1", Day: now.Format(time.DateOnly), Facts: []Fact{
		{ID: "deal:one", Kind: "deal", Entries: []Entry{{Record: task, Head: "TASK confirm date"}}},
		{ID: "deal:two", Kind: "deal", Entries: []Entry{{Record: other, Head: "NOTE signed"}}},
	}}
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	own, _ := review.records.RefOf(task)
	foreign, _ := review.records.RefOf(other)
	if own == "" || foreign == "" {
		t.Fatal(review.Evidence)
	}
	for _, tc := range []struct{ ref, want string }{{own, task}, {foreign, ""}, {task, ""}, {"r88", ""}, {"", ""}} {
		raw := fmt.Sprintf(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Ask the owner to confirm the date.","review":"","evidence":%q},{"id":"f2","action":"routine","why":"Signed yesterday.","review":""}]}`, tc.ref)
		result, err := review.Accept(json.RawMessage(raw))
		if err != nil || len(result.Decisions) != 2 || result.Decisions[0].Evidence != tc.want {
			t.Fatalf("reference %q: %+v, %v", tc.ref, result.Decisions, err)
		}
	}
}

func TestReviewTracksActivitySourcesBeyondDirectCitations(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	base, tool, linked := ids.NewV7(), ids.NewV7(), ids.NewV7()
	in := Input{Reader: "rep", Revision: "1", Day: now.Format(time.DateOnly), Subjects: &model.Subjects{Activities: []ids.UUID{base}}, Facts: []Fact{{ID: "open", Kind: "deal", Summary: "Decision", Record: tool.String()}}}
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Include("activity", tool.String()); err != nil {
		t.Fatal(err)
	}
	r.Observation(json.RawMessage(fmt.Sprintf(`{"record_type":"activity","id":"%s"}`, tool)), json.RawMessage(fmt.Sprintf(`{"related":"%s"}`, linked)))
	out, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date.","review":""}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []ids.UUID{base, tool, linked} {
		if !out.ActivitySources[id.String()] {
			t.Errorf("missing dependency %s", id)
		}
	}
}

func TestReviewWithoutCompleteSourceProofCannotSurviveAMessageScrub(t *testing.T) {
	now := time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC)
	company := ids.NewV7()
	in := Input{Reader: "rep", Revision: "1", Day: now.Format(time.DateOnly), Subjects: &model.Subjects{}, Facts: []Fact{
		{ID: "deal:a", Kind: "deal", Summary: "Confirm the date", Record: company.String()},
		{ID: "lead:b", Kind: "lead", Summary: "Vendor pitch"},
	}}
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Include("company", company.String()); err != nil {
		t.Fatal(err)
	}
	r.Observation(json.RawMessage(fmt.Sprintf(`{"record_type":"company","id":"%s"}`, company)), json.RawMessage(`{"profile_fields":[{"field":"country","value":"DE"}]}`))
	prior, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date."},{"id":"f2","action":"skip","why":"Vendor pitch."}]}`))
	if err != nil || prior.ActivitySources != nil {
		t.Fatalf("profile without source IDs must stay unproven, got %v, %v", prior.ActivitySources, err)
	}
	// Older publications can have a source list even with an untracked profile.
	prior.ActivitySources = map[string]bool{}
	prior.UsedTools, prior.Reads = true, r.Reads
	in.Prior = &prior
	in = in.VerifyLeadReads(t.Context(), now, func(context.Context, time.Time, Input) func([]ReadProof) bool {
		return func(reads []ReadProof) bool { return len(reads) == 1 && reads[0] == r.Reads[0] }
	})
	reused, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reused.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Confirm the date."}]}`))
	if err != nil || len(got.Decisions) != 2 || got.ActivitySources != nil {
		t.Fatalf("reused advice lost its unproven source, got %v, %v", got, err)
	}
}

func taskReview(t *testing.T, in Input) *Review {
	t.Helper()
	in.Reader, in.Revision, in.Day = "rep", "2", "2026-06-17"
	review, err := Prepare(in, time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	return review
}

func taskAnswer(why string) json.RawMessage {
	return json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"` + why + `","review":""}]}`)
}

func TestAnUnsupportedTaskOwnerReplacesOnlyTheExplanation(t *testing.T) {
	t.Parallel()
	members := []string{"Sara Lindqvist", "Omar Haddad", "Will Smith", "Mark Jones", "Ana Silva", "Ana Costa", "May"}
	task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the confirmation"}
	for why, replace := range map[string]bool{
		"Sara Lindqvist owns this quote, so chase her.":  true,
		"Ask for it today; Sara has the installer slot.": true,
		"Omar Haddad": true,
		"Send the confirmation before the installer releases the slot.": false,
		"The buyer will respond, so mark the quote as sent.":            false,
		"Sara needs it first.":                    false,
		"Hope the slot holds; Ana will confirm.":  false,
		"Sarah from the buyer side asked for it.": false,
		"The buyer may need the order by Friday.": false,
	} {
		got, err := taskReview(t, Input{Members: members, Facts: []Fact{task}}).Accept(taskAnswer(why))
		want := why
		if replace {
			want = task.Summary
		}
		if err != nil || got.First != task.ID || len(got.Decisions) != 1 || got.Decisions[0].Why != want {
			t.Errorf("%q: want %q, got %+v, %v", why, want, got.Decisions, err)
		}
	}
}

func TestAnUnsafeTaskTitleCannotReplaceADisputedReason(t *testing.T) {
	t.Parallel()
	task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Call f1"}
	review := taskReview(t, Input{Members: []string{"Sara Lindqvist"}, Facts: []Fact{task}})
	got, err := review.Accept(taskAnswer("Ask Sara Lindqvist to call."))
	if err != nil || len(got.Decisions) != 1 || !strings.Contains(got.Decisions[0].Why, "task assignment") {
		t.Fatalf("expected no model label, got %+v, %v", got.Decisions, err)
	}
	if _, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"Sara Lindqvist owns this."}]}`)); err == nil {
		t.Fatal("a disputed owner hid an obligation")
	}
}

func TestATaskReasonMayNameWhoseWordsTheTaskEvidenceCarries(t *testing.T) {
	t.Parallel()
	task := Fact{
		ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the confirmation",
		Entries: []Entry{{Record: "mail", Head: "RECEIVED", Text: "Sara Lindqvist asked for the slot."}},
	}
	in := Input{Members: []string{"Sara Lindqvist"}, Facts: []Fact{task}}
	if _, err := taskReview(t, in).Accept(taskAnswer("Sara Lindqvist asked for it, so send it today.")); err != nil {
		t.Errorf("a name the task's history carries was refused: %v", err)
	}
}

func TestAColleagueNamedAsAnotherFactsHolderIsKnownWithoutARoster(t *testing.T) {
	t.Parallel()
	review := taskReview(t, Input{TaskTitles: map[string]string{"task": "Send the quote"}, Facts: []Fact{
		{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the quote; source mail"},
		{ID: "deal", Kind: "deal", Owner: "colleague Sara Lindqvist", Summary: "Quiet deal"},
	}})
	answer := `{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Sara Lindqvist owns this.","review":""},{"id":"f2","action":"routine","why":"Quiet.","review":""}]}`
	got, err := review.Accept(json.RawMessage(answer))
	if err != nil || got.Partial || got.First != "task" || len(got.Decisions) != 2 || got.Decisions[0].Why != "Send the quote" || got.Decisions[1].Why != "Quiet." {
		t.Fatalf("want the task title and the independent deal advice, got %+v, %v", got.Decisions, err)
	}
}

func TestACutShortRosterIsNotChecked(t *testing.T) {
	t.Parallel()
	task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send the confirmation"}
	in := Input{Members: []string{"Sara Lindqvist"}, MembersPartial: true, Facts: []Fact{task}}
	if _, err := taskReview(t, in).Accept(taskAnswer("Sara Lindqvist owns this.")); err != nil {
		t.Errorf("a partial roster was checked: %v", err)
	}
}

func TestARenamedMemberChangesTheRosterDigest(t *testing.T) {
	t.Parallel()
	before := Input{Members: []string{"Sara Lindqvist", "Omar Haddad"}}.RosterDigest()
	if before != (Input{Members: []string{"omar  haddad", "Sara Lindqvist"}}).RosterDigest() {
		t.Error("the same roster in another order or spacing changed the digest")
	}
	if before == (Input{Members: []string{"Sara Berg", "Omar Haddad"}}).RosterDigest() {
		t.Error("a renamed member left the digest unchanged")
	}
	if before == (Input{Members: []string{"Sara Lindqvist", "Omar Haddad"}, MembersPartial: true}).RosterDigest() {
		t.Error("a cut roster has the digest of a whole one")
	}
}

func TestDisputedHandoffCannotDelayADueTaskOrBreakAPause(t *testing.T) {
	t.Parallel()
	task := Fact{ID: "task", Kind: "task", Owner: "me", Obligation: true, Summary: "Send quote", Due: "2026-06-17"}
	response := json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","review":"2026-06-18","why":"Sara Lindqvist has it."}]}`)
	for _, tc := range []struct{ pause, due, action string }{
		{"", "2026-06-17", "check"},
		{"", "2026-06-17T09:01:00Z", "routine"},
		{"2026-06-18", "2026-06-19", "wait"},
	} {
		task.WaitingUntil, task.Due = tc.pause, tc.due
		review := taskReview(t, Input{Members: []string{"Sara Lindqvist"}, Facts: []Fact{task}})
		got, err := review.Accept(response)
		if err != nil || len(got.Decisions) != 1 || got.Decisions[0].Action != tc.action || got.Decisions[0].Review != tc.pause || got.Decisions[0].Why != task.Summary {
			t.Errorf("%+v: %+v, %v", tc, got.Decisions, err)
		}
	}
}

func TestDisputedSecondTaskKeepsACommitmentDuringAPause(t *testing.T) {
	t.Parallel()
	title := strings.Repeat("確認", longestReason)
	r := taskReview(t, Input{Members: []string{"Sara Lindqvist"}, TaskTitles: map[string]string{"second": title}, Facts: []Fact{
		{ID: "first", Kind: "task", Owner: "me", Obligation: true, Summary: "Return the call"},
		{ID: "second", Kind: "task", Owner: "me", Obligation: true, Summary: title, Due: "2026-06-17", WaitingUntil: "2026-06-19"},
	}})
	got, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Return the call."},{"id":"f2","action":"check","why":"Ask Sara Lindqvist for an update."}]}`))
	if err != nil || len(got.Decisions) != 2 || got.First != "first" || got.Decisions[0].Why != "Return the call." {
		t.Fatalf("lost first action: %+v, %v", got.Decisions, err)
	}
	second := got.Decisions[1]
	if second.ID != "second" || second.Action != "check" || utf8.RuneCountInString(second.Why) != longestReason+1 || !strings.HasSuffix(second.Why, "…") {
		t.Errorf("second action: %+v", second)
	}
}

func TestPausedDealDoesNotHideTodaysWork(t *testing.T) {
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-17", Facts: []Fact{
		{ID: "paused", Kind: "deal", Summary: "Wait until Friday.", WaitingUntil: "2026-06-19"},
		{ID: "call", Kind: "task", Summary: "Call the buyer today.", Owner: "me", Obligation: true},
	}}, time.Date(2026, 6, 17, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, first := range []string{"f1", "f2", "f3"} {
		out, err := review.Accept(json.RawMessage(`{"first":"` + first + `","decisions":[{"id":"f1","action":"wait","why":"Buyer asked for Friday.","review":"2026-06-19"},{"id":"f2","action":"act","why":"Call the buyer.","review":""}]}`))
		if first != "f2" {
			if err == nil {
				t.Fatalf("accepted invalid priority %s", first)
			}
			continue
		}
		if err != nil || out.First != "call" || out.Partial || len(out.Decisions) != 2 || out.Decisions[0].Action != waitAction {
			t.Fatalf("%s: %+v %v", first, out, err)
		}
	}
}

func TestOnlyCompleteEvidenceCanPublishAQuietDay(t *testing.T) {
	t.Parallel()
	in := Input{Reader: "seller", Revision: "1", Day: "2026-06-17"}
	result := Result{Reader: in.Reader, Revision: in.Revision, Day: in.Day}
	if !in.CanPublish(result) {
		t.Fatal("complete quiet day was lost")
	}
	in.Partial = true
	if in.CanPublish(result) {
		t.Fatal("missing source replaced the plan")
	}
	in.Partial = false
	result.Partial = true
	if in.CanPublish(result) {
		t.Fatal("incomplete answer replaced the plan")
	}
}

func TestPartialReviewProtectsOnlyOpenPriorities(t *testing.T) {
	t.Parallel()
	in := Input{
		Reader: "seller", Revision: "2", Day: "2026-06-17", Partial: true,
		Facts: []Fact{{ID: "deal"}, {ID: "task"}}, Prior: &Result{Decisions: []Decision{{ID: "task", Action: checkFirst}}},
	}
	result := Result{
		Reader: in.Reader, Revision: in.Revision, Day: in.Day, Partial: true,
		Decisions: []Decision{{ID: "deal", Action: routineAction}},
	}
	if in.CanPublish(result) {
		t.Fatal("lost open task to an incomplete review")
	}
	result.Decisions[0].Action = actNow
	result.Decisions = append(result.Decisions, Decision{ID: "task", Action: checkFirst, PriorityOnly: true})
	if in.CanPublish(result) {
		t.Fatal("a placeholder and another action displaced the open task")
	}
	result.Decisions[1].PriorityOnly = false
	if !in.CanPublish(result) {
		t.Fatal("a checked replacement for the same task was refused")
	}
	result.Decisions[0].Action, result.Decisions[1].Action = routineAction, routineAction
	if in.CanPublish(result) {
		t.Fatal("a partial review retired every priority")
	}
	result.Decisions[0].Action = actNow
	result.Decisions = result.Decisions[:1]
	in.Prior.Decisions[0].PriorityOnly = true
	if in.CanPublish(result) {
		t.Fatal("an unrelated action displaced an omitted task")
	}
	result.Decisions[0].Action = routineAction
	in.Facts[1].WaitingUntil = "2026-06-20"
	if !in.CanPublish(result) {
		t.Fatal("paused work blocked a valid update")
	}
	in.Facts[1].Obligation = true
	in.Facts[1].Due = "2026-06-19T08:00:00Z"
	if in.CanPublish(result) {
		t.Fatal("lost a commitment due during the pause")
	}
	in.Facts = in.Facts[:1]
	if !in.CanPublish(result) {
		t.Fatal("a completed task blocked the new deal review")
	}
}

func TestAReviewLastsTheWholeDayWhenTheNextMidnightIsSkipped(t *testing.T) {
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 9, 5, 10, 0, 0, 0, zone)
	review, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-09-05", Facts: []Fact{{ID: "deal:a", Kind: "deal", Owner: "me", Summary: "Hall"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	result, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Nothing is due.","review":""}]}`))
	if want := time.Date(2026, 9, 6, 1, 0, 0, 0, zone); err != nil || !result.Next.Equal(want) {
		t.Fatalf("review ends at %s, want %s: %v", result.Next, want, err)
	}
}
