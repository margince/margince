// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dealstatus

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	dealsapi "github.com/margince/margince/backend/internal/contracts/deals"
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
	row, err := storedRow(f, x, standing, f.now, 30)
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

func TestAScheduledStandingTurnsActNowAtItsInstantWhenTheTaskHasATime(t *testing.T) {
	f := standingFacts()
	tomorrow := standingNow.Add(24 * time.Hour)
	doc := storedFrom(t, f, standingExtras{tasks: []activities.OpenTask{taskDueOn(tomorrow)}})
	if doc.State != StateScheduled {
		t.Fatalf("stored state %s, want scheduled", doc.State)
	}
	if got := StateAt(standingNow, time.UTC, doc).State; got != StateScheduled {
		t.Errorf("today shows %s, want scheduled", got)
	}
	if got := StateAt(tomorrow.Add(-time.Hour), time.UTC, doc).State; got != StateScheduled {
		t.Errorf("an hour before its time shows %s, want scheduled", got)
	}
	if got := StateAt(tomorrow, time.UTC, doc).State; got != StateActNow {
		t.Errorf("at its time shows %s, want act_now", got)
	}
}

func TestADateOnlyTaskTurnsActNowForItsWholeDay(t *testing.T) {
	f := standingFacts()
	tomorrow := standingNow.Add(24 * time.Hour)
	dated := taskDueOn(tomorrow)
	dated.DueHasTime = false
	doc := storedFrom(t, f, standingExtras{tasks: []activities.OpenTask{dated}})
	if got := StateAt(tomorrow.Add(-time.Hour), time.UTC, doc).State; got != StateActNow {
		t.Errorf("a date-only task on its day shows %s, want act_now", got)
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

func TestASuggestedStandingKeepsTheItemItHidesAndShowsItAtItsTime(t *testing.T) {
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
	if early := StateAt(tomorrow.Add(-time.Hour), time.UTC, doc); early.State != StateSuggested {
		t.Errorf("an hour before the task's time shows %s, want suggested", early.State)
	}
	shown := StateAt(tomorrow, time.UTC, doc)
	if shown.State != StateActNow || shown.Source.Kind != SourceTask || shown.Source.ActivityID != task.ID || shown.Owner != OwnerSeller {
		t.Errorf("at the task's time shows %+v, want act_now citing the task", shown)
	}
}

func TestTheStoredDocumentCarriesEvidenceIdsAndNoWords(t *testing.T) {
	f := standingFacts()
	mail := ids.NewV7()
	piece := readinessFrom(mail, buyerreadiness.BudgetConfirmed, standingNow.Add(-time.Hour))
	piece.Passage = "Finance approved the budget of 90000 euros."
	request := inboundMail(standingNow.Add(-time.Hour))
	x := standingExtras{requests: []commonapi.Activity{request}, readiness: []signals.Readiness{piece}}
	standing := standingOfFacts(f, standingExtras{requests: x.requests, readiness: x.readiness, hours: nineToFiveHours})
	row, err := storedRow(f, x, standing, standingNow, 30)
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
	x := standingExtras{requests: []commonapi.Activity{inboundMail(standingNow.Add(-time.Hour))}}
	standing := standingOfFacts(f, standingExtras{requests: x.requests, hours: nineToFiveHours})
	first, err := storedRow(f, x, standing, standingNow, 30)
	if err != nil {
		t.Fatal(err)
	}
	second, err := storedRow(f, x, standing, standingNow.Add(time.Minute), 30)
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

func TestAStoredMoveKeepsIdsAndDropsEveryWrittenArgument(t *testing.T) {
	contact, activity := ids.NewV7(), ids.NewV7()
	move := dealsapi.DealStatusCardMove{Action: ActionCreateTask, Arguments: &map[string]any{
		"subject": "Call Annabelle about the 90000 euro budget", "request_activity_id": activity,
		"links": []map[string]any{{"entity_type": "contact", "entity_id": contact}},
	}}
	kept := IDArguments(move)
	if kept == nil {
		t.Fatal("the move lost every operand")
	}
	if _, has := (*kept)["subject"]; has || len(*kept) != 2 {
		t.Errorf("kept %v, want only the activity id and the links", *kept)
	}
	if named, ok := NamedActivity(dealsapi.DealStatusCardMove{Arguments: kept}); !ok || named != activity {
		t.Errorf("the kept arguments name %v, want %v", named, activity)
	}
	if got := NamedContacts(dealsapi.DealStatusCardMove{Arguments: kept}); len(got) != 1 || got[0] != contact {
		t.Errorf("the kept arguments name contacts %v, want %v", got, contact)
	}
}

func TestAReaderWhoCannotOpenTheEvidenceLosesTheMoveAndTheReadinessItem(t *testing.T) {
	cited, hidden, contact := ids.NewV7(), ids.NewV7(), ids.NewV7()
	doc := Stored{
		State: StateActNow, Source: storedRef{Kind: SourceRequest, ActivityID: &cited},
		Readiness: []storedReadiness{{ActivityID: cited}, {ActivityID: hidden}},
		Move: &storedMove{
			Action: ActionCreateTask, Contacts: []ids.UUID{contact},
			Arguments: &map[string]any{"request_activity_id": cited.String()},
		},
	}
	readable := map[ids.UUID]bool{cited: true}
	got := admitStored(doc, readable, map[ids.UUID]bool{}, map[ids.UUID]bool{})
	if got.Move != nil || !got.MoveWithheld || len(got.Readiness) != 1 {
		t.Errorf("admitted %+v, want no move and one readiness item", got)
	}
	got = admitStored(doc, readable, map[ids.UUID]bool{}, map[ids.UUID]bool{contact: true})
	if got.Move == nil {
		t.Error("a reader who may open everything lost the move")
	}
	got = admitStored(doc, map[ids.UUID]bool{}, nil, nil)
	if got.State != StateWaiting || got.Source.Kind != SourceNone || got.Move != nil {
		t.Errorf("a reader who cannot open the source sees %+v, want waiting with no source", got)
	}
}

func TestASuggestionFallsBackWhenTheReaderCannotOpenEnoughOfItsEvidence(t *testing.T) {
	cited, other, contact := ids.NewV7(), ids.NewV7(), ids.NewV7()
	doc := Stored{
		State: StateSuggested, Owner: OwnerMargince, Source: storedRef{Kind: SourceReadiness, ActivityID: &cited},
		DueAt: new(standingNow), Readiness: []storedReadiness{{ActivityID: cited}, {ActivityID: other, ContactID: &contact}},
	}
	both := map[ids.UUID]bool{cited: true, other: true}
	for label, tc := range map[string]struct {
		activity, contact map[ids.UUID]bool
		want              State
	}{
		"everything readable": {both, map[ids.UUID]bool{contact: true}, StateSuggested},
		"a hidden message":    {map[ids.UUID]bool{cited: true}, map[ids.UUID]bool{contact: true}, StateWaiting},
		"a hidden contact":    {both, nil, StateWaiting},
	} {
		got := admitStored(doc, tc.activity, tc.contact, nil)
		if got.State != tc.want {
			t.Errorf("%s: state %s, want %s", label, got.State, tc.want)
		}
		if tc.want == StateWaiting && (got.DueAt != nil || got.Source.Kind != SourceNone || len(got.Readiness) != 0) {
			t.Errorf("%s: %+v still shows the suggestion's time, source or evidence", label, got)
		}
	}
}

func TestTheBoundaryIsTheNextClockRuleToFire(t *testing.T) {
	f := standingFacts()
	start := standingNow.Add(3 * time.Hour)
	f.nextMeeting = &activities.BookedMeeting{ID: ids.NewV7(), StartsAt: start}
	x := standingExtras{hours: nineToFiveHours}
	standing := standingOfFacts(f, x)
	got := boundaryOf(f, x, standing, storedOf(f, x, standing), 30)
	if got == nil || !got.Equal(start) {
		t.Errorf("boundary %v, want the meeting start %v", got, start)
	}
	f.nextMeeting = nil
	if got := boundaryOf(f, x, standingOfFacts(f, x), Stored{}, 30); got != nil {
		t.Errorf("boundary %v with nothing on the clock, want none", got)
	}
}

func TestASuggestionIsRecomputedOnceItsReadinessAgesOut(t *testing.T) {
	f := standingFacts()
	f.now = time.Date(2026, 8, 28, 18, 0, 0, 0, time.UTC) // Friday evening: the suggested call is on Monday.
	older := f.now.Add(-readinessMaxAge + 23*time.Hour)
	x := standingExtras{hours: nineToFiveHours, readiness: []signals.Readiness{
		readinessFrom(ids.NewV7(), buyerreadiness.ContractTermsAsked, f.now.Add(-24*time.Hour)),
		readinessFrom(ids.NewV7(), buyerreadiness.ProcurementAsked, older),
	}}
	standing := standingOfFacts(f, x)
	if standing.State != StateSuggested {
		t.Fatalf("two fresh pieces = %s, want Suggested", standing.State)
	}
	expires := older.Add(readinessMaxAge)
	got := boundaryOf(f, x, standing, storedOf(f, x, standing), 30)
	if got == nil || !got.After(expires) || got.After(expires.Add(time.Millisecond)) {
		t.Fatalf("boundary %v, want just after the older piece ages out at %v", got, expires)
	}
	f.now = expires
	if state := standingOfFacts(f, x).State; state != StateSuggested {
		t.Errorf("at exactly %v old the piece still counts, got %s", readinessMaxAge, state)
	}
	f.now = *got
	if state := standingOfFacts(f, x).State; state == StateSuggested {
		t.Errorf("recomputed at the boundary %v = %s, want no suggestion", got, state)
	}
}

func TestAReaderReceivesNoIdOfWhatTheyCannotOpen(t *testing.T) {
	source, hiddenRequest, hiddenMail, hiddenCited := ids.NewV7(), ids.NewV7(), ids.NewV7(), ids.NewV7()
	hiddenContact, openContact := ids.NewV7(), ids.NewV7()
	doc := Stored{
		State: StateActNow, Source: storedRef{Kind: SourceRequest, ActivityID: &source},
		RequestIDs: []ids.UUID{source, hiddenRequest},
		Readiness:  []storedReadiness{{ActivityID: source}, {ActivityID: hiddenMail, ContactID: &hiddenContact}},
		Contacts:   []ids.UUID{openContact, hiddenContact},
		Evidence:   []ids.UUID{source, hiddenRequest, hiddenMail, hiddenCited},
		Move: &storedMove{
			Action: ActionCreateTask, EvidenceIDs: []ids.UUID{hiddenCited},
			Contacts: []ids.UUID{hiddenContact},
		},
	}
	got := admitStored(doc, map[ids.UUID]bool{source: true}, map[ids.UUID]bool{openContact: true}, map[ids.UUID]bool{})
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []ids.UUID{hiddenRequest, hiddenMail, hiddenCited, hiddenContact} {
		if strings.Contains(string(raw), hidden.String()) {
			t.Errorf("the reader's document carries the hidden id %s: %s", hidden, raw)
		}
	}
	if !strings.Contains(string(raw), source.String()) || !strings.Contains(string(raw), openContact.String()) {
		t.Errorf("the reader lost an id they may open: %s", raw)
	}
}
