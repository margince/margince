// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/attention"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/contacts"

	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

func TestDatedWordsRequireEveryOriginalFactAndSubject(t *testing.T) {
	t.Parallel()
	passport, contact := ids.NewV7(), ids.NewV7()
	fact := homereview.Fact{ID: "deal:one", Summary: "First offer", Entries: []homereview.Entry{{Record: "mail", Text: "Please reply"}}}
	in := homereview.Input{Facts: []homereview.Fact{fact}, Subjects: model.AboutContacts(contact), Policy: "assess", Language: "en"}
	result := homereview.Result{ActivitySources: map[string]bool{"mail": true}}
	in.Dependencies = map[string][]string{fact.ID: {"company:b", "contact:a"}}
	proof := displayProof(in, passport, result)
	in.Dependencies[fact.ID] = []string{"contact:a", "company:b", "contact:a"}
	if !proof.covers(in, passport) {
		t.Fatal("dependency order changed the proof")
	}
	in.Dependencies[fact.ID] = []string{"contact:a"}
	if proof.covers(in, passport) {
		t.Fatal("missing company passed verification")
	}
	in.Dependencies[fact.ID] = []string{"contact:a", "company:b"}
	in.Facts = append(in.Facts, homereview.Fact{ID: "deal:two", Summary: "New request"})
	in.Subjects.Contacts = append(in.Subjects.Contacts, ids.NewV7())
	if !proof.covers(in, passport) {
		t.Fatal("an additional record prevented verification")
	}
	if proof.covers(in, ids.NewV7()) {
		t.Fatal("a different grant inherited the words")
	}
	changed := in
	changed.Subjects = model.AboutContacts(ids.NewV7())
	if proof.covers(changed, passport) {
		t.Fatal("the original contact is missing")
	}
	changed = in
	changed.Policy = "different instructions"
	if proof.covers(changed, passport) {
		t.Fatal("the reviewer changed")
	}
	changed = in
	changed.Partial = true
	if proof.covers(changed, passport) {
		t.Fatal("partial sources cannot confirm earlier words")
	}
	in.Facts[0].Entries[0].Text = "Removed"
	if proof.covers(in, passport) {
		t.Fatal("an edit to the original mail passed")
	}
	for _, unverified := range []homereview.Result{
		{ActivitySources: result.ActivitySources, UsedTools: true},
		{ActivitySources: result.ActivitySources, Inherited: true},
		{ActivitySources: result.ActivitySources, Partial: true},
		{},
	} {
		if displayProof(in, passport, unverified).covers(in, passport) {
			t.Fatal("unverified input restored shared prose")
		}
	}
}

func TestDatedPriorityCannotCarryWordsOrAuthorityAcrossRecords(t *testing.T) {
	t.Parallel()
	in := homereview.Input{Facts: []homereview.Fact{
		{ID: "deal:one", Entries: []homereview.Entry{{Record: "shared"}}},
		{ID: "lead:two", SourceActivity: "shared"},
		{ID: "activity:three", SourceActivity: "mine"},
	}}
	hidden := homereview.Decision{ID: "deal:one", Action: "act"}
	kept := homereview.Decision{ID: "activity:three", Action: "act", Why: "Other buyer", NextStep: "Call", SuggestDeal: true}
	var saved publication
	saved.First = hidden.ID
	saved.Decisions = []homereview.Decision{hidden, {ID: "lead:two", Action: "check"}, kept}
	saved.WorkVersions = map[string]string{kept.ID: "same"}
	saved.WinProbability = map[string]int{hidden.ID: 70}
	proof := displayProof(in, ids.NewV7(), saved.Result)
	visible := map[string]bool{"deal:one": true, "lead:two": true, "activity:three": true, "history:mine": true}
	out := saved.priorities(proof.admitted(visible), "Check latest activity")
	want := homereview.Decision{ID: kept.ID, Action: "check", PriorityOnly: true, Why: "Check latest activity"}
	if len(out.Decisions) != 1 || out.Decisions[0] != want || out.First != kept.ID || out.WorkVersions[kept.ID] != "same" || out.WinProbability != nil || !out.Partial {
		t.Fatalf("unsafe projection %+v", out)
	}
	delete(visible, "history:mine")
	if len(saved.priorities(proof.admitted(visible), "Check").Decisions) != 0 {
		t.Fatal("a missing task source kept its rank")
	}
}

func TestDatedPriorityInEachLanguage(t *testing.T) {
	t.Parallel()
	langcopytest.Census(t, datedWords)
}

func TestPendingReviewCannotDeferAnUnansweredLead(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	reader, lead, task := ids.NewV7(), ids.NewV7(), ids.NewV7()
	rows := []contacts.HomeLead{{ID: task, NextTaskDueAt: &now}, {ID: lead, OwesReply: true, HasEmail: true}}
	stamp := reviewStamp{reader: reader, passport: ids.NewV7(), revision: ids.NewV7(), valid: true}
	stamp.access[0] = 1
	stamp.proof = savedReview{Access: stamp.access, Advice: true}
	result := homereview.Result{
		Reader: reader.String(), Revision: stamp.revision.String(), At: now.Add(-time.Hour), LeadSources: true,
		Decisions: []homereview.Decision{{ID: "lead:" + lead.String(), Action: "skip", LeadIntent: "vendor", Why: "Offers training."}},
	}
	body, err := json.Marshal(publication{Access: stamp.access, Result: result})
	if err != nil {
		t.Fatal(err)
	}
	check := func(coverage briefapi.HomeReviewCoverage, first ids.UUID) {
		t.Helper()
		p, err := (Read{stamp: stamp, body: body}).Priorities(t.Context(), nil)
		if err != nil || p.Review.Coverage != coverage || len(p.Review.Decisions) != 1 || p.Review.Decisions[0].Why != "Offers training." {
			t.Fatalf("unexpected review %+v: %v", p.Review, err)
		}
		if order := attention.LeadOrder(rows, now, &p.Review); len(order) != 2 || order[0] != first {
			t.Fatalf("order %v for %s, want %s first", order, coverage, first)
		}
	}
	check(briefapi.HomeReviewCoverageComplete, task)
	stamp.valid = false
	check(briefapi.HomeReviewCoveragePending, lead)
}

func TestPendingReviewDropsOriginalWordsAtThreeDays(t *testing.T) {
	at := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	stamp := reviewStamp{reader: ids.NewV7(), passport: ids.NewV7(), revision: ids.NewV7()}
	stamp.access[0] = 1
	stamp.proof = savedReview{Access: stamp.access, Advice: true}
	saved := homereview.Result{
		Reader: stamp.reader.String(), Revision: stamp.revision.String(), At: at, LeadSources: true,
		Decisions: []homereview.Decision{{ID: "lead:one", Action: "check", Why: "Old advice"}},
	}
	body, err := json.Marshal(publication{Access: stamp.access, Result: saved})
	if err != nil {
		t.Fatal(err)
	}
	for _, age := range []time.Duration{71 * time.Hour, 72 * time.Hour} {
		stamp.readAt = at.Add(age)
		_, found, err := (Read{stamp: stamp, body: body}).Result()
		if err != nil || found != (age < 72*time.Hour) {
			t.Fatalf("age %v found %v: %v", age, found, err)
		}
	}
}
