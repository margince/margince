// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/signals"
	"github.com/margince/margince/backend/internal/shared/kernel/buyerreadiness"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

func storedFrom(t *testing.T, f facts, x standingExtras) Stored {
	t.Helper()
	if x.hours.Loc == nil {
		x.hours = nineToFiveHours
	}
	standing := standingOfFacts(f, x)
	row, err := storedRow(f, x, standing, f.now)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := DecodeStored(row.Document)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func taskDueOn(due time.Time) activities.OpenTask {
	at := due
	return activities.OpenTask{ID: ids.NewV7(), Subject: "Send the list", DueAt: &at, DueHasTime: true}
}

func TestAScheduledStandingTurnsActNowOnItsDay(t *testing.T) {
	f := standingFacts()
	tomorrow := standingNow.Add(24 * time.Hour)
	doc := storedFrom(t, f, standingExtras{tasks: []activities.OpenTask{taskDueOn(tomorrow)}})
	if doc.State != StateScheduled {
		t.Fatalf("stored state %s, want scheduled", doc.State)
	}
	if got := StateAt(standingNow, time.UTC, doc).State; got != StateScheduled {
		t.Errorf("today shows %s, want scheduled", got)
	}
	if got := StateAt(tomorrow.Add(-time.Hour), time.UTC, doc).State; got != StateActNow {
		t.Errorf("on its day shows %s, want act_now", got)
	}
}

// StateAt must give the state standingOf gives when it runs again at that moment.
func TestStateAtAgreesWithStandingOfRunLater(t *testing.T) {
	task := taskDueOn(standingNow.Add(26 * time.Hour))
	x := standingExtras{tasks: []activities.OpenTask{task}}
	doc := storedFrom(t, standingFacts(), x)
	for _, hours := range []int{0, 10, 14, 15, 26, 40, 72} {
		later := standingFacts()
		later.now = standingNow.Add(time.Duration(hours) * time.Hour)
		want := standingOfFacts(later, x).State
		if got := StateAt(later.now, time.UTC, doc).State; got != want {
			t.Errorf("%dh later StateAt = %s, standingOf = %s", hours, got, want)
		}
	}
}

func TestASuggestedStandingKeepsTheItemItHidesAndShowsItOnItsDay(t *testing.T) {
	f := standingFacts()
	tomorrow := standingNow.Add(24 * time.Hour)
	task := taskDueOn(tomorrow)
	x := standingExtras{
		tasks: []activities.OpenTask{task},
		readiness: []signals.Readiness{
			readinessFrom(ids.NewV7(), buyerreadiness.BudgetConfirmed, standingNow.Add(-2*time.Hour)),
			readinessFrom(ids.NewV7(), buyerreadiness.LegalCleared, standingNow.Add(-time.Hour)),
		},
	}
	doc := storedFrom(t, f, x)
	if doc.State != StateSuggested || doc.Pending == nil || doc.Pending.Source.ActivityID == nil || *doc.Pending.Source.ActivityID != task.ID {
		t.Fatalf("stored %+v, want suggested with the task pending", doc)
	}
	shown := StateAt(tomorrow.Add(-time.Hour), time.UTC, doc)
	if shown.State != StateActNow || shown.Source.Kind != SourceTask || shown.Source.ActivityID != task.ID || shown.Owner != OwnerSeller {
		t.Errorf("on the task's day shows %+v, want act_now citing the task", shown)
	}
}

func TestTheStoredDocumentCarriesEvidenceIdsAndNoWords(t *testing.T) {
	f := standingFacts()
	mail := ids.NewV7()
	piece := readinessFrom(mail, buyerreadiness.BudgetConfirmed, standingNow.Add(-time.Hour))
	piece.Passage = "Finance approved the budget of 90000 euros."
	request := inboundMail(standingNow.Add(-time.Hour))
	x := standingExtras{requests: []crmcontracts.Activity{request}, readiness: []signals.Readiness{piece}}
	standing := standingOfFacts(f, standingExtras{requests: x.requests, readiness: x.readiness, hours: nineToFiveHours})
	row, err := storedRow(f, x, standing, standingNow)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(row.Document), "Finance approved") {
		t.Errorf("the document carries the buyer's words: %s", row.Document)
	}
	doc, err := DecodeStored(row.Document)
	if err != nil {
		t.Fatal(err)
	}
	cited := map[ids.UUID]bool{}
	for _, id := range doc.Evidence {
		cited[id] = true
	}
	if !cited[ids.UUID(request.Id)] || !cited[mail] {
		t.Errorf("evidence %v lacks the request %v or the readiness mail %v", doc.Evidence, request.Id, mail)
	}
	if row.State != string(StateActNow) || row.Version != StandingVersion || row.DueHasTime == nil {
		t.Errorf("row columns %+v do not repeat the document", row)
	}
}

func TestTheStoredDocumentRoundTripsAndIsStable(t *testing.T) {
	f := standingFacts()
	x := standingExtras{requests: []crmcontracts.Activity{inboundMail(standingNow.Add(-time.Hour))}}
	standing := standingOfFacts(f, standingExtras{requests: x.requests, hours: nineToFiveHours})
	first, err := storedRow(f, x, standing, standingNow)
	if err != nil {
		t.Fatal(err)
	}
	second, err := storedRow(f, x, standing, standingNow.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if string(first.Document) != string(second.Document) {
		t.Errorf("one standing serialised twice differs:\n%s\n%s", first.Document, second.Document)
	}
	var back Stored
	if err := json.Unmarshal(first.Document, &back); err != nil || back.State != standing.State || back.Source.Kind != standing.Source.Kind {
		t.Errorf("round trip gave %+v, %v", back, err)
	}
}
