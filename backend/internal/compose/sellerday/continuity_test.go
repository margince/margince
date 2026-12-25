// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"testing"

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
