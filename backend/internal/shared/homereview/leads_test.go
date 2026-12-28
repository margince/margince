// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDealSuggestionsRequireTheBuyersOwnRequest(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	const request = "Please quote the\nwarehouse rollout."
	const quote = "quote the warehouse rollout"
	for _, tc := range []struct {
		name, kind, evidence, intent, passage, wantIntent string
		wantDeal                                          bool
	}{
		{"specific scope", "lead", request, "buyer", quote, "buyer", true},
		{"outbound only", "lead", "", "buyer", quote, "unclear", false},
		{"uncited", "lead", request, "buyer", "", "buyer", false},
		{"fragment", "lead", request, "buyer", "the", "buyer", false},
		{"wrong enquiry", "lead", request, "buyer", "budget for training", "buyer", false},
		{"vendor", "lead", request, "vendor", quote, "vendor", false},
		{"hiring", "lead", request, "recruitment", quote, "recruitment", false},
		{"prospect", "lead", "", "prospect", quote, "prospect", false},
		{"guest appearance", "lead", "", "non_sales", quote, "non_sales", false},
		{"spam", "lead", request, "spam", quote, "spam", false},
		{"unrecognized", "lead", request, "hot", quote, "unclear", false},
		{"non-lead", "task", request, "buyer", quote, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "current", Facts: []Fact{
				{ID: "subject", Kind: tc.kind, Summary: "Seller sent: quote the warehouse rollout. Budget for training.", BuyerEvidence: []string{tc.evidence}, Obligation: true},
			}}
			r, err := Prepare(in, now)
			if err != nil {
				t.Fatal(err)
			}
			answer := json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"act","why":"Send the promised diagram today.","review":"","lead_intent":"` + tc.intent + `","suggest_deal":true,"deal_quote":"` + tc.passage + `"}]}`)
			out, err := r.Accept(answer)
			if err != nil || out.First != "subject" || out.Partial || len(out.Decisions) != 1 {
				t.Fatalf("lost the promise: %+v, %v", out, err)
			}
			if d := out.Decisions[0]; d.LeadIntent != tc.wantIntent || d.SuggestDeal != tc.wantDeal || d.Action != "act" {
				t.Fatalf("wrong classification: %+v", d)
			}
			if _, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"Vendor.","review":"","lead_intent":"vendor"}]}`)); err == nil {
				t.Fatal("intent overrode an obligation")
			}
		})
	}
}

func TestLeadSuggestionReusedOnlyWhileTheEvidenceIsVisible(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "current", Facts: []Fact{
		{ID: "lead", Kind: "lead", BuyerEvidence: []string{"Tuesday works.", "Budget for the rollout?"}},
	}}
	r, err := Prepare(in, now)
	if err != nil || !strings.Contains(r.Evidence, `"buyer_evidence":["Tuesday works.","Budget for the rollout?"]`) {
		t.Fatalf("missing enquiry: %v", err)
	}
	out, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Discuss scope.","review":"","lead_intent":"buyer","suggest_deal":true,"deal_quote":"Budget for the rollout?"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := json.Marshal(out)
	if err != nil || strings.Contains(string(saved), "Budget for") || strings.Contains(string(saved), "deal_quote") {
		t.Fatalf("raw quotation persisted: %s, %v", saved, err)
	}
	if err := json.Unmarshal(saved, &in.Prior); err != nil {
		t.Fatal(err)
	}
	next := now.AddDate(0, 0, 1)
	in.Day = next.Format(time.DateOnly)
	r, err = Prepare(in, next)
	if err != nil || r.NeedsModel() {
		t.Fatalf("unchanged lead sent for another assessment: %v", err)
	}
	cached, err := r.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(cached.Decisions) != 1 || !cached.Decisions[0].SuggestDeal || cached.Decisions[0].LeadIntent != "buyer" {
		t.Fatalf("lost validated assessment: %+v %v", cached, err)
	}
	in.Facts[0].BuyerEvidence = nil
	r, err = Prepare(in, next)
	if err != nil || !r.NeedsModel() || strings.Contains(r.Evidence, "rollout") {
		t.Fatalf("a hidden enquiry still authorized a deal: %v", err)
	}
}

func TestWithheldLeadDoesNotSpendAnotherReviewUntilEvidenceChanges(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "first", Facts: []Fact{{ID: "lead:a", Kind: "lead", Summary: "Withheld"}}}
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"unknown","why":"The message is withheld.","review":"","lead_intent":"unclear"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &saved
	in.Revision = "other work changed"
	again, err := Prepare(in, now)
	if err != nil || again.NeedsModel() {
		t.Fatalf("repeated unchanged review: %v", err)
	}
	in.Facts[0].BuyerEvidence = []string{"Please quote the network audit."}
	changed, err := Prepare(in, now)
	if err != nil || !changed.NeedsModel() {
		t.Fatalf("new message not reviewed: %v", err)
	}
}

func TestInitialLeadBatchKeepsObligationsAndOnlySendsTheRemainderNextTime(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "current"}
	for i := range 25 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%d", i), Kind: "lead", Summary: fmt.Sprintf("Record %d.", i)})
	}
	in.Facts = append(in.Facts, Fact{ID: "lead:request", Kind: "lead", Summary: "Send dates.", Obligation: true})
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	var rows struct {
		Facts   []Fact
		Partial bool
	}
	if err := json.Unmarshal([]byte(first.Evidence), &rows); err != nil {
		t.Fatal(err)
	}
	if !rows.Partial || len(rows.Facts) != 25 || rows.Facts[24].Summary != "Send dates." {
		t.Fatal("a new request was lost in the import")
	}
	var ds []Decision
	for _, f := range rows.Facts {
		d := Decision{ID: f.ID, Action: "routine", Why: "No open question."}
		if f.Obligation {
			d.Action = "act"
			d.Why = "Send dates."
		}
		ds = append(ds, d)
	}
	ds[0], ds[24] = ds[24], ds[0]
	answer, err := json.Marshal(map[string]any{"first": rows.Facts[24].ID, "decisions": ds})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := first.Accept(answer)
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &saved
	next, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(next.Evidence), &rows); err != nil {
		t.Fatal(err)
	}
	if rows.Partial || len(rows.Facts) != 1 || rows.Facts[0].Summary != "Record 24." {
		t.Fatalf("unexpected next batch: %+v", rows)
	}
}

func TestOnlyACitedLeadRefusalCanReleaseItsOwnReply(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		kind, intent, quote string
		ok                  bool
	}{
		{"lead", "opt_out", "no more email", true},
		{"lead", "declined", "chose another supplier", true},
		{"lead", "non_sales", "no more email", false},
		{"lead", "opt_out", "no more", false},
		{"lead", "opt_out", "send a quote for 40 seats", false},
		{"lead", "opt_out", "Not interested", false},
		{"lead", "opt_out", "do not email me", true},
		{"lead", "declined", "obsolete request", false},
		{"task", "declined", "chose another supplier", false},
	} {
		in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "today", Facts: []Fact{{Kind: tc.kind, ID: "subject", Summary: "Overdue", Obligation: true, BuyerEvidence: []string{"We chose another supplier, no more email.", "obsolete request"}}}}
		switch tc.quote {
		case "do not email me":
			in.Facts[0].BuyerEvidence = []string{"Please do not email me again."}
		case "Not interested":
			in.Facts[0].BuyerEvidence = []string{"Not interested in the basic plan. Please send a quote for 40 seats."}
		case "send a quote for 40 seats":
			in.Facts[0].BuyerEvidence = []string{"Please send a quote for 40 seats"}
		}
		r, err := Prepare(in, now)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.Accept(json.RawMessage(fmt.Sprintf(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"Declined.","review":"","lead_intent":%q,"deal_quote":%q}]}`, tc.intent, tc.quote)))
		if (err == nil) != tc.ok || tc.ok && (len(got.Decisions) != 1 || got.Decisions[0].LeadIntent != "non_sales" || got.Decisions[0].SuggestDeal) {
			t.Errorf("%+v: %+v, %v", tc, got, err)
		}
	}
}

func TestPartialRefusalKeepsTheConversationAvailableForReview(t *testing.T) {
	for _, intent := range []string{"opt_out", "declined"} {
		f := Fact{ID: "lead", Kind: leadKind, Obligation: true, BuyerEvidence: []string{"Please cancel my order. Do not email me."}, Entries: []Entry{{Head: "RECEIVED", Record: "message"}}}
		raw := json.RawMessage(fmt.Sprintf(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"","lead_intent":%q,"deal_quote":"Do not email me."}]}`, intent))
		got, err := taskReview(t, Input{Language: "en", Facts: []Fact{f}}).Accept(raw)
		if err != nil || len(got.Decisions) != 1 || got.Partial {
			t.Fatalf("review lost: %+v %v", got, err)
		}
		d := got.Decisions[0]
		if d.Action != routineAction || d.LeadIntent != unclearIntent || d.SuggestDeal || !strings.Contains(d.Why, "latest message") {
			t.Fatalf("lost open request: %+v", d)
		}
		f.Obligation = false
		quiet, err := taskReview(t, Input{Facts: []Fact{f}}).Accept(raw)
		if err != nil || len(quiet.Decisions) != 1 || quiet.Decisions[0].Action != skipAction {
			t.Fatalf("unexpected work: %+v %v", quiet, err)
		}
	}
}

func TestLeadReasonProtectsEveryPartOfTheExplanation(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 9, 14, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "first", Facts: []Fact{{ID: "lead:history", Kind: "lead", HistoryOnly: true}}}
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"next_step", "what_happened"} {
		for _, value := range []string{"Call f1", strings.Repeat("x", longestReason) + " f1"} {
			raw := fmt.Sprintf(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"They met.",%q:%q}]}`, field, value)
			if _, err := review.Accept(json.RawMessage(raw)); err == nil {
				t.Errorf("accepted invalid %s", field)
			}
		}
	}
	out, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"They declined.","lead_engagement":"rejection","what_happened":"A seller called.","next_step":"No action."}]}`))
	if err != nil || len(out.Decisions) != 1 || out.Decisions[0].Action != "skip" || out.Decisions[0].Engagement != "rejection" {
		t.Fatalf("lost the refusal: %+v, %v", out, err)
	}
}

func TestCommercialHistoryNeedsAQuoteFromThatLead(t *testing.T) {
	t.Parallel()
	f := Fact{Kind: leadKind, HistoryOnly: true, Entries: []Entry{{Text: "Asked for a rollout plan in July."}}}
	m := modelDecision{DealQuote: "please send pricing", Action: actNow, Engagement: "commercial", SuggestDeal: true}
	if d := m.grounded(&f, "en"); d.Engagement != "uncertain" || d.Action != routineAction || d.SuggestDeal {
		t.Fatalf("unsupported: %+v", d)
	}
	m.DealQuote = "Asked for a rollout plan"
	if d := m.grounded(&f, "en"); d.Engagement != "uncertain" {
		t.Fatal("our outbound offer was treated as buyer interest")
	}
	f.Entries[0].Keep = true
	if d := m.grounded(&f, "en"); d.Engagement != "commercial" || d.Action != routineAction || d.SuggestDeal {
		t.Fatalf("supported: %+v", d)
	}
}

func TestAnExpiredLeadWaitReplacesItsNextStepWithoutAnotherModelCall(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "one", Language: "en", Facts: []Fact{{ID: "lead:casey", Kind: leadKind}}}
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","review":"2026-06-16","why":"Casey requested time to review the quote.","next_step":"No action until June 16."}]}`))
	if err != nil {
		t.Fatal(err)
	}
	tomorrow := now.AddDate(0, 0, 1)
	saved.Decisions[0].Why = "Casey " + strings.Repeat("x", longestReason-34)
	in.Prior, in.Day = &saved, tomorrow.Format(time.DateOnly)
	review, err := Prepare(in, tomorrow)
	if err != nil || review.NeedsModel() {
		t.Fatalf("unchanged lead needed another assessment: %v", err)
	}
	result, err := review.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(result.Decisions) != 1 {
		t.Fatalf("missing follow-up: %v", err)
	}
	d := result.Decisions[0]
	if d.Action != checkFirst || d.Review != "" || !strings.Contains(d.NextStep, "Check") || strings.Contains(d.LeadReason(), "No action") || !strings.Contains(d.LeadReason(), "Casey") {
		t.Fatalf("expired advice: %+v", d)
	}
}

func TestBusyImportGivesEveryQuietLeadATurn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller"}
	for i := range 48 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%02d", i), Kind: leadKind})
	}
	seen := map[string]bool{}
	for round := range 8 {
		at := now.AddDate(0, 0, round)
		in.Day = at.Format(time.DateOnly)
		in.Revision = in.Day
		for j := range 24 {
			in.Facts[j].Summary = fmt.Sprintf("Revised vendor pitch %d on day %d", j, round)
		}
		r, err := Prepare(in, at)
		if err != nil {
			t.Fatal(err)
		}
		var body struct{ Facts []Fact }
		if err := json.Unmarshal([]byte(r.Evidence), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Facts) != 24 {
			t.Fatalf("round %d sent %d leads", round, len(body.Facts))
		}
		var decisions []Decision
		for _, f := range body.Facts {
			decisions = append(decisions, Decision{ID: f.ID, Action: "skip", Why: "Vendor pitch."})
		}
		answer, err := json.Marshal(map[string]any{"first": "", "decisions": decisions})
		if err != nil {
			t.Fatal(err)
		}
		saved, err := r.Accept(answer)
		if err != nil || !in.CanPublish(saved) {
			t.Fatalf("round %d cannot publish: %v", round, err)
		}
		for _, d := range saved.Decisions {
			seen[d.ID] = true
		}
		in.Prior = &saved
	}
	if len(seen) != len(in.Facts) {
		t.Fatalf("reviewed %d of %d quiet leads", len(seen), len(in.Facts))
	}
}

func TestNewLeadsCannotDisplaceAChangedPriorityAfterACompleteReview(t *testing.T) {
	now := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	in := Input{Reader: "rep", Day: "2026-12-23", Revision: "one", Facts: []Fact{{ID: "lead:kept", Kind: "lead", Summary: "Price enquiry."}}}
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Accept(json.RawMessage(`{"first":"f1","decisions":[{"id":"f1","action":"check","why":"Check delivery dates.","review":"","lead_intent":"prospect"}]}`))
	if err != nil || p.Partial {
		t.Fatal(err)
	}
	in.Prior = &p
	in.Revision = "two"
	in.Facts = nil
	for i := range 30 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%d", i), Kind: "lead", Summary: "New contact."})
	}
	in.Facts = append(in.Facts, Fact{ID: "lead:kept", Kind: "lead", Summary: "Revised delivery request."})

	r, err = Prepare(in, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var body struct{ Facts []Fact }
	if err = json.Unmarshal([]byte(r.Evidence), &body); err != nil {
		t.Fatal(err)
	}
	var ds []Decision
	found := false
	for _, f := range body.Facts {
		if f.Summary == "Revised delivery request." {
			found = true
		}
		ds = append(ds, Decision{ID: f.ID, Action: "check", Why: "Check delivery dates.", LeadIntent: "prospect"})
	}
	a, err := json.Marshal(map[string]any{"first": ds[0].ID, "decisions": ds})
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Accept(a)
	if err != nil {
		t.Fatal(err)
	}
	if !found || !in.CanPublish(result) {
		t.Errorf("changed priority retained=%t submitted=%d publishable=%t", found, len(ds), in.CanPublish(result))
	}
}

func TestHistoryBackfillKeepsThePlanOnlyWhileEvidenceMatches(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "current"}
	for i := range 20 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("task:%d", i), Kind: "task", Summary: "Prepare the offer.", Obligation: true})
	}
	for i := range 30 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%d", i), Kind: leadKind, Summary: "Former supplier.", HistoryOnly: true})
	}
	for batch := range 2 {
		r, err := Prepare(in, now)
		if err != nil {
			t.Fatal(err)
		}
		var rows struct{ Facts []Fact }
		if err := json.Unmarshal([]byte(r.Evidence), &rows); err != nil {
			t.Fatal(err)
		}
		first := ""
		var decisions []Decision
		for i, f := range rows.Facts {
			d := Decision{ID: f.ID, Action: "routine", Why: "No order."}
			if batch == 0 && i == 0 {
				first = f.ID
				d.Action = "act"
				d.Why = "Send the offer."
			}
			if f.HistoryOnly {
				d.LeadIntent = "vendor"
				d.Engagement = "networking"
				d.Happened = "They offered services."
				d.NextStep = "No follow-up."
			} else if batch == 1 {
				t.Fatal("sent unchanged work again")
			}
			decisions = append(decisions, d)
		}
		answer, err := json.Marshal(map[string]any{"first": first, "decisions": decisions})
		if err != nil {
			t.Fatal(err)
		}
		saved, err := r.Accept(answer)
		if err != nil || !in.CanPublish(saved) || saved.First != "task:0" || saved.Partial != (batch == 0) {
			t.Fatalf("batch %d first %q partial %t: %v", batch, saved.First, saved.Partial, err)
		}
		in.Prior = &saved
		if batch == 0 {
			changed := in
			changed.Revision = "different"
			for _, test := range []struct {
				in Input
				at time.Time
			}{{changed, now}, {in, saved.Next.Add(-time.Minute)}} {
				check := test.in
				prior := saved
				if check.Revision == in.Revision {
					prior.Next = test.at
				}
				check.Prior = &prior
				again, err := Prepare(check, test.at)
				if err != nil || !strings.Contains(again.Evidence, "Prepare the offer.") {
					t.Fatalf("stale work reused: %v", err)
				}
			}
		}
	}
	if len(in.Prior.Decisions) != len(in.Facts) || !in.Unchanged(now, nil) {
		t.Fatal("the full import should be reusable")
	}
}

func TestShortHistoriesShareTheReviewWithActiveWork(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	in := Input{Reader: "seller", Day: now.Format(time.DateOnly), Revision: "one"}
	for i := range 20 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("task:%d", i), Kind: taskKind, Obligation: true, Summary: "Reply to customer."}, Fact{ID: fmt.Sprintf("lead:%d", i), Kind: leadKind, HistoryOnly: true, Summary: "Supplier."})
	}
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	var prompt struct {
		Facts   []Fact
		Partial bool
	}
	if err := json.Unmarshal([]byte(r.Evidence), &prompt); err != nil {
		t.Fatal(err)
	}
	if prompt.Partial || len(prompt.Facts) != len(in.Facts) {
		t.Fatalf("sent %d of %d records", len(prompt.Facts), len(in.Facts))
	}
}

func TestLeadAdviceExpiresOnTheFirstRelevantBoundary(t *testing.T) {
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, why, review string
		days              int
		linked, refresh   bool
	}{
		{"quiet", "No open question.", "", 6, false, false},
		{"week", "No open question.", "", 7, false, true},
		{"routine date", "No open question.", "2026-06-16", 1, false, true},
		{"relative", "Try Friday.", "", 1, false, true},
		{"Vietnamese weekday", "Gọi thứ tư.", "", 1, false, true},
		{"linked", "No open question.", "", 1, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := Input{Reader: "rep", Day: now.Format(time.DateOnly), Revision: "one", Language: "en", Facts: []Fact{{ID: "lead:casey", Kind: leadKind, Thread: "quote"}}}
			r, err := Prepare(in, now)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := r.Accept(json.RawMessage(fmt.Sprintf(`{"first":"","decisions":[{"id":"f1","action":"routine","why":%q,"review":%q}]}`, tc.why, tc.review)))
			if err != nil {
				t.Fatal(err)
			}
			at := now.AddDate(0, 0, tc.days)
			in.Prior, in.Day = &saved, at.Format(time.DateOnly)
			if tc.linked {
				in.Facts = append(in.Facts, Fact{ID: "deal:x", Kind: dealKind, Thread: "quote"})
			}
			next, err := Prepare(in, at)
			if err != nil || (len(next.reused) == 0) != tc.refresh {
				t.Fatalf("refresh %v: %v", tc.refresh, err)
			}
		})
	}
}
