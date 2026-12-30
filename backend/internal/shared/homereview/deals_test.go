// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package homereview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func reviewedDeal(t *testing.T) (Input, time.Time) {
	t.Helper()
	now := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	deal := ids.MustParse("0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d01")
	note := ids.MustParse("0198f3a1-7c42-7e0b-9d51-2a6f4b8c2d02")
	in := Input{
		Reader: "member", Day: "2026-06-15", Revision: "first", Language: "en", Policy: "rank", QuietDeals: map[string]string{"deal:a": "teammate"},
		Subjects: &model.Subjects{Deals: []ids.UUID{deal}, Activities: []ids.UUID{note}},
		Facts:    []Fact{{ID: "deal:a", Kind: "deal", ReaderRole: "account_owner", Owner: "colleague", Record: deal.String(), Summary: "Inspection", Thread: "shared-mail", Entries: []Entry{{Record: note.String(), Text: "Budget frozen."}}}},
	}
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Buyer paused spending.","evidence":"r2"}]}`))
	if err != nil || saved.Decisions[0].Evidence != note.String() {
		t.Fatalf("missing source: %+v %v", saved, err)
	}
	in.Prior = &saved
	in.Revision = "update"
	return in, now.Add(time.Hour)
}

func TestRoutineBriefSurvivesUnrelatedWorkWithOriginalSource(t *testing.T) {
	in, now := reviewedDeal(t)
	in.Subjects.Activities = append(in.Subjects.Activities, ids.NewV7())
	in.Subjects.Deals = append(in.Subjects.Deals, ids.NewV7())
	in.Facts = append(in.Facts, Fact{ID: "activity:b", Kind: "task", Record: in.Subjects.Deals[1].String(), Summary: "Send quote", Obligation: true})
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	fresh := in
	fresh.QuietDeals = nil
	full, err := Prepare(fresh, now)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("full review %d evidence bytes, with reuse %d", len(full.Evidence), len(r.Evidence))
	if len(r.Evidence) >= len(full.Evidence) || !strings.Contains(full.Evidence, "Inspection") {
		t.Fatal("expected to omit only the quiet deal")
	}
	if !r.NeedsModel() || strings.Contains(r.Evidence, "Inspection") || !strings.Contains(r.Evidence, "Send quote") {
		t.Fatal(r.Evidence)
	}
	if _, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Override"}]}`)); err == nil {
		t.Fatal("accepted hidden deal")
	}
	got, err := r.Accept(json.RawMessage(`{"first":"f2","decisions":[{"id":"f2","action":"act","why":"Send quote."}]}`))
	if err != nil || !in.CanPublish(got) || got.First != "activity:b" || len(got.Decisions) != 2 || got.Decisions[1] != in.Prior.Decisions[0] || !got.ActivitySources[got.Decisions[1].Evidence] {
		t.Fatalf("merge: %+v %v", got, err)
	}
	in.Prior = &got
	in.Facts = in.Facts[:1]
	in.Subjects.Deals = in.Subjects.Deals[:1]
	next, err := Prepare(in, now.Add(time.Hour))
	if err != nil || next.NeedsModel() {
		t.Fatalf("unchanged quiet deal still needs inference: %v", err)
	}
	final, err := next.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
	if err != nil || len(final.Decisions) != 1 || final.First != "" || !in.CanPublish(final) {
		t.Fatalf("quiet day: %+v %v", final, err)
	}
}

func TestChangedOrUnprovenDealReturnsToReview(t *testing.T) {
	for name, change := range map[string]func(*Input){
		"lost deal":       func(in *Input) { in.Subjects.Deals = nil },
		"another filing":  func(in *Input) { in.Subjects.Deals = append(in.Subjects.Deals, in.Subjects.Deals[0]) },
		"new roster":      func(in *Input) { in.Members = []string{"Alex"} },
		"task":            func(in *Input) { in.Facts[0].Obligation = true },
		"due":             func(in *Input) { in.Facts[0].Due = in.Day },
		"prior gaps":      func(in *Input) { in.Prior.Unassessed = []string{"task"} },
		"lost source":     func(in *Input) { in.Subjects.Activities = nil },
		"missing proof":   func(in *Input) { in.Prior.ActivitySources = nil },
		"old publication": func(in *Input) { in.Prior.DealEvidence = nil },
		"reader":          func(in *Input) { in.Reader = "other" },
		"owner":           func(in *Input) { in.QuietDeals["deal:a"] = "new owner" },
		"expired":         func(in *Input) { in.Prior.Next = in.Prior.At.Add(time.Hour) },
		"partial":         func(in *Input) { in.Partial = true },
		"read":            func(in *Input) { in.Prior.UsedTools = true },
		"waiting":         func(in *Input) { in.Facts[0].WaitingUntil = "2026-06-17" },
		"active":          func(in *Input) { in.Prior.Decisions[0].Action = "check" },
		"new content":     func(in *Input) { in.Facts[0].Entries[0].Text = "Need quote today" },
		"wrong citation":  func(in *Input) { in.Prior.Decisions[0].Evidence = in.Facts[0].Record },
		"clock":           func(in *Input) { in.Prior.Decisions[0].Why = "Due tomorrow." },
		"language":        func(in *Input) { in.Language = "de" },
		"policy":          func(in *Input) { in.Policy = "different" },
		"related task": func(in *Input) {
			in.Facts = append(in.Facts, Fact{ID: "task", Kind: "task", SourceActivity: in.Facts[0].Entries[0].Record})
		},
		"same thread": func(in *Input) {
			in.Facts = append(in.Facts, Fact{ID: "sent", Kind: "sent", Thread: in.Facts[0].Thread})
		},
	} {
		t.Run(name, func(t *testing.T) {
			in, now := reviewedDeal(t)
			change(&in)
			r, err := Prepare(in, now)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(r.Evidence, "Inspection") || strings.Contains(r.Evidence, "Buyer paused spending.") {
				t.Fatal(r.Evidence)
			}
		})
	}
}

func TestQuietBriefKeepsTheBusinessFactAndDropsOnlyTheVerifiedOwnerLabel(t *testing.T) {
	now := time.Date(2026, 6, 15, 9, 0, 0, 0, time.UTC)
	r, err := Prepare(Input{Reader: "rep", Revision: "1", Day: "2026-06-15", Facts: []Fact{
		{ID: "deal:one", Kind: "deal", Owner: "colleague Kim", ReaderRole: "account_owner", Summary: "Samples"},
	}}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ reason, want string }{
		{"Owned by Kim; on 3 May Pat requested samples.", "On 3 May Pat requested samples."},
		{"Kim holds this deal; approval depends on testing.", "Approval depends on testing."},
		{"Kim owns this deal; Éric asked for samples.", "Éric asked for samples."},
		{"Owned by Kim Lee; on 3 May Pat requested samples.", "Owned by Kim Lee; on 3 May Pat requested samples."},
		{"Kim sent the quote; Pat requested samples.", "Kim sent the quote; Pat requested samples."},
		{"Owned by Kim; ", "Owned by Kim; "},
	} {
		out, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"` + tc.reason + `"}]}`))
		if err != nil || len(out.Decisions) != 1 || out.Decisions[0].Why != tc.want {
			t.Fatalf("%q: %+v, %v", tc.reason, out, err)
		}
	}
}

func TestShortenedDealCannotSeedAnotherReview(t *testing.T) {
	in, now := reviewedDeal(t)
	in.Facts[0].Entries[0].Text = strings.Repeat("Inspection postponed. ", 200)
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Inspection postponed.","evidence":"r2"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &saved
	next, err := Prepare(in, now.Add(time.Hour))
	if err != nil || !next.NeedsModel() {
		t.Fatalf("shortened evidence reused: %v", err)
	}
}

func TestLeadProofCannotAuthorizeAChangedDeal(t *testing.T) {
	in, now := reviewedDeal(t)
	in.Prior.LeadSources = true
	in.Prior.LeadEvidence = map[string]string{"deal:a": "obsolete"}
	in.Facts[0].Entries[0].Text = "The buyer approved the purchase."
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if !review.NeedsModel() || !strings.Contains(review.Evidence, "approved the purchase") {
		t.Fatal("reused a brief without its deal proof")
	}
}

func TestLeadEvidenceCannotExtendAnExpiredDealBrief(t *testing.T) {
	in, now := reviewedDeal(t)
	in.Prior.LeadSources = true
	in.Prior.LeadEvidence = map[string]string{"deal:a": "obsolete"}
	in.Prior.Next = now
	r, err := Prepare(in, now)
	if err != nil || !r.NeedsModel() || !strings.Contains(r.Evidence, "Inspection") {
		t.Fatalf("expired deal bypassed review: %v", err)
	}
}

func TestQuietImportRetainsOnlyTheProvenLeadFromAMixedReview(t *testing.T) {
	t.Parallel()
	in, now := reviewedDeal(t)
	in.Facts = append(in.Facts, Fact{ID: "lead:buyer", Kind: leadKind, Summary: "Planning next year."})
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f2","action":"routine","why":"Wait for budget approval.","lead_intent":"prospect"}]}`))
	if err != nil || len(saved.Decisions) != 2 {
		t.Fatalf("mixed review: %+v, %v", saved, err)
	}
	in.Prior = &saved
	in.Revision = "import"
	for i := range 25 {
		in.Facts = append(in.Facts, Fact{ID: fmt.Sprintf("lead:%d", i), Kind: leadKind, Summary: "Vendor introduction."})
	}
	r, err := Prepare(in, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.reused) != 1 || r.reused[0] != saved.Decisions[0] || !strings.Contains(r.Evidence, "Inspection") {
		t.Fatal("the partial import must reopen the deal and retain the independent lead")
	}
	var answers []string
	for _, f := range in.Facts {
		if ref, ok := r.ids.RefOf(f.ID); ok {
			answers = append(answers, fmt.Sprintf(`{"id":%q,"action":"routine","why":"Wait for a reply."}`, ref))
		}
	}
	out, err := r.Accept(json.RawMessage(`{"first":"","decisions":[` + strings.Join(answers, ",") + `]}`))
	if err != nil || !out.Partial || len(out.Decisions) != 26 || len(out.LeadEvidence) != 25 || len(out.DealEvidence) != 0 {
		t.Fatalf("partial review: %d decisions, %d lead proofs, %d deal proofs, %v", len(out.Decisions), len(out.LeadEvidence), len(out.DealEvidence), err)
	}
	for _, d := range out.Decisions {
		if strings.HasPrefix(d.ID, "lead:") && out.LeadEvidence[d.ID] == "" {
			t.Fatalf("missing proof for %s", d.ID)
		}
	}
}

func TestQuietDealKeepsItsCitedReasonWithoutCreatingWork(t *testing.T) {
	in, now := reviewedDeal(t)
	in.Prior = nil
	review, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	out, err := review.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"skip","why":"Buyer paused spending.","evidence":"r2"}]}`))
	if err != nil || out.Partial || out.First != "" || len(out.Decisions) != 1 || out.Decisions[0].Action != routineAction || out.Decisions[0].Why != "Buyer paused spending." || out.Decisions[0].Evidence != in.Facts[0].Entries[0].Record {
		t.Fatalf("quiet deal: %+v %v", out, err)
	}
}

func TestDailyCopiesNeverRenewAQuietDeal(t *testing.T) {
	in, start := reviewedDeal(t)
	for day := 1; day <= 7; day++ {
		at := start.AddDate(0, 0, day)
		in.Day = at.Format(time.DateOnly)
		r, err := Prepare(in, at)
		if err != nil || r.NeedsModel() != (day == 7) {
			t.Fatalf("day %d: review %v, error %v", day, r, err)
		}
		if day < 7 {
			saved, err := r.Accept(json.RawMessage(`{"first":"","decisions":[]}`))
			if err != nil {
				t.Fatal(err)
			}
			in.Prior = &saved
		}
	}
}

func TestSharedQuietMailBindsBothDealBriefs(t *testing.T) {
	in, now := reviewedDeal(t)
	second := ids.NewV7()
	sibling := in.Facts[0]
	sibling.ID, sibling.Record = "deal:b", second.String()
	in.Subjects.Deals = append(in.Subjects.Deals, second)
	in.Facts = append(in.Facts, sibling)
	in.QuietDeals[sibling.ID] = "other"
	in.Prior = nil
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := r.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"routine","why":"Buyer paused spending.","evidence":"r2"},{"id":"f2","action":"routine","why":"Buyer paused spending.","evidence":"r2"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &saved
	next, err := Prepare(in, now)
	if err != nil || next.NeedsModel() {
		t.Fatalf("unchanged shared mail needed another read: %v", err)
	}
	in.Facts[1].Summary = "Budget approved"
	changed, err := Prepare(in, now)
	if err != nil || len(changed.reused) != 0 {
		t.Fatalf("reused advice across a linked change: %v", err)
	}
}

func TestQuietDealWaitEndsOnItsReviewDay(t *testing.T) {
	in, now := reviewedDeal(t)
	in.Prior = nil
	first, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := first.Accept(json.RawMessage(`{"first":"","decisions":[{"id":"f1","action":"wait","review":"2026-06-17","why":"Buyer paused spending.","evidence":"r2"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	in.Prior = &saved
	in.Day = "2026-06-16"
	quiet, err := Prepare(in, now.AddDate(0, 0, 1))
	if err != nil || quiet.NeedsModel() {
		t.Fatalf("unchanged wait required another call: %v", err)
	}
	in.Day = "2026-06-17"
	due, err := Prepare(in, now.AddDate(0, 0, 2))
	if err != nil || !due.NeedsModel() {
		t.Fatalf("wait survived its review date: %v", err)
	}
}

func TestShortenedDocumentHistoryDoesNotAuthorizeReuse(t *testing.T) {
	in, now := reviewedDeal(t)
	for i := range 12 {
		in.Facts[0].Documents = append(in.Facts[0].Documents, DealDocument{
			Version: ids.NewV7(), Name: fmt.Sprintf("Order %d.pdf", i),
		})
	}
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.input.Partial || !strings.Contains(r.Evidence, `"documents_omitted":true`) || !r.NeedsModel() || len(r.dealEvidence) > 0 || strings.Contains(r.Evidence, "Order 11.pdf") {
		t.Fatalf("unbounded or reusable partial history: %s", r.Evidence)
	}
}

func TestUnsignedAddendumPreservesQuietNeighbour(t *testing.T) {
	in, now := reviewedDeal(t)
	other := ids.NewV7()
	in.Subjects.Deals = append(in.Subjects.Deals, other)
	row := Fact{ID: "deal:b", Record: other.String(), Kind: "deal", Summary: "Expansion"}
	for i := range 8 {
		row.Documents = append(row.Documents, DealDocument{Version: ids.NewV7(), Name: fmt.Sprintf("Order %d", i), SignedOn: "2026-06-12"})
	}
	row.Documents = append(row.Documents, DealDocument{Version: ids.NewV7(), Name: "Addendum", Replaces: row.Documents[0].Version.String()})
	in.Facts = append(in.Facts, row)
	r, err := Prepare(in, now)
	if err != nil {
		t.Fatal(err)
	}
	if r.input.Partial || len(r.reused) != 1 || r.reused[0].ID != "deal:a" || !strings.Contains(r.Evidence, "Addendum") || strings.Contains(r.Evidence, "Order 0") {
		t.Fatalf("expected current addendum and quiet neighbour: %s", r.Evidence)
	}
}
