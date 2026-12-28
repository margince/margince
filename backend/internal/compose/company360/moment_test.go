// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/owedwork"
)

var momentNow = time.Date(2026, 9, 2, 12, 0, 0, 0, time.UTC)

func due(days int) *time.Time {
	at := momentNow.AddDate(0, 0, days)
	return &at
}

func commitment(body string, dueInDays int, who string) contacts.CompanyCommitment {
	return contacts.CompanyCommitment{
		ID:          ids.NewV7(),
		ContactID:   ids.From[ids.ContactKind](ids.NewV7()),
		ContactName: who,
		Body:        body,
		SourceQuote: "Ich schicke es Ihnen.",
		ActivityID:  ids.NewV7(),
		DueAt:       due(dueInDays),
		OccurredAt:  momentNow.AddDate(0, 0, -30),
	}
}

// stepsOf pairs tasks with their filing moments, the way the read hands them to
// the card. Every task here was filed thirty days ago unless a case says
// otherwise, so a tie-break on the filing moment is visible rather than
// accidental.
func stepsOf(rows ...companiesapi.Company360NextStep) ([]companiesapi.Company360NextStep, []time.Time) {
	filed := make([]time.Time, len(rows))
	for i := range rows {
		filed[i] = momentNow.AddDate(0, 0, -30)
	}
	return rows, filed
}

// accountMomentOf reads as one call at the call sites, where pairing tasks with
// their filing moments is not the thing under test.
func accountMomentOf(
	tasks []companiesapi.Company360NextStep, claims []contacts.CompanyCommitment,
) commonapi.ContactMoment {
	rows, filed := stepsOf(tasks...)
	return momentCopyFor("en").accountMoment(momentNow, rows, filed, claims)
}

// tasksOf is the account's open tasks, as the read hands them over.
func tasksOf(rows ...companiesapi.Company360NextStep) []companiesapi.Company360NextStep {
	return rows
}

func task(subject string, dueInDays int) companiesapi.Company360NextStep {
	return companiesapi.Company360NextStep{
		ActivityId: openapi_types.UUID(ids.NewV7()),
		Subject:    subject,
		DueAt:      due(dueInDays),
	}
}

// The company page had no card at all: an account could owe three promises and
// open on a screen that said nothing about any of them.
func TestAnAccountWithAnOverduePromiseSaysSo(t *testing.T) {
	got := accountMomentOf(nil, []contacts.CompanyCommitment{
		commitment("Send the signed order form", -4, "Carol Wagner"),
	})

	if got.Rule != commonapi.ContactMomentRuleOverduePromise {
		t.Fatalf("rule = %q, want overdue_promise", got.Rule)
	}
	if got.Headline != "You owe Carol Wagner: Send the signed order form" {
		t.Errorf("headline = %q; an account card has to name who is waiting", got.Headline)
	}
	if got.WhyNow != "Due 4 days ago and still open." {
		t.Errorf("why-now = %q, want the lateness", got.WhyNow)
	}
	if got.Evidence[0].Snippet == nil {
		t.Error("no quote; the sentence the promise was made in is what a claim carries")
	}
}

// The same rule the contact page uses: which of the two places a promise was
// recorded may not decide what a reader is shown.
func TestTheAccountCardRanksBothSourcesByDateAlone(t *testing.T) {
	claim := []contacts.CompanyCommitment{commitment("Send the quote", -1, "Carol Wagner")}

	// The task slipped longer ago, so the claim — the latest slip — leads.
	got := accountMomentOf(tasksOf(task("Return the redlines", -20)), claim)
	if got.Headline != "You owe Carol Wagner: Send the quote" {
		t.Errorf("headline = %q, want the promise that slipped most recently", got.Headline)
	}

	// Reverse the dates and the task leads, on the same rule.
	older := []contacts.CompanyCommitment{commitment("Send the quote", -20, "Carol Wagner")}
	got = accountMomentOf(tasksOf(task("Return the redlines", -1)), older)
	if got.Headline != "You owe them: Return the redlines" {
		t.Errorf("headline = %q, want the task, whose deadline passed most recently", got.Headline)
	}
}

// A promise still ahead is owed and belongs on the card; only an account with
// nothing outstanding gets the quiet state.
func TestAnUpcomingPromiseIsTheCard(t *testing.T) {
	got := accountMomentOf(nil, []contacts.CompanyCommitment{
		commitment("Send the security questionnaire", 3, "Carol Wagner"),
	})
	if got.Rule != commonapi.ContactMomentRuleOpenPromise {
		t.Fatalf("rule = %q, want open_promise", got.Rule)
	}
	if got.WhyNow != "Due in 3 days." {
		t.Errorf("why-now = %q, want the deadline still ahead", got.WhyNow)
	}
}

func TestAnAccountOwingNothingGetsTheQuietState(t *testing.T) {
	got := accountMomentOf(nil, nil)
	if got.Rule != commonapi.ContactMomentRuleNothingNeeded {
		t.Errorf("rule = %q, want nothing_needed", got.Rule)
	}
	if got.Headline == "" {
		t.Error("the quiet state is an answer, not a blank card")
	}
}

// The quiet card speaks for the promises it read and not for the page. The
// same payload carries the suggestions the rules found, so a card claiming
// nothing needs the reader today would be contradicted by the rows beside it
// — and this card never looked at what those rows fired on.
func TestTheQuietAccountCardClaimsOnlyThePromisesItRead(t *testing.T) {
	got := accountMomentOf(nil, nil)
	if got.Headline != "Nothing is owed to this company" {
		t.Errorf("headline = %q, want a claim bounded by what the card checked", got.Headline)
	}
	if !strings.Contains(got.WhyNow, "promise") {
		t.Errorf("why-now = %q, want the promise scope the headline claims", got.WhyNow)
	}
}

// Two promises on one account must dismiss apart. The dismissal is one row per
// claim key, so a key naming only the rung would let putting the first away
// silence the second.
func TestTwoAccountPromisesDismissApart(t *testing.T) {
	first := momentCopyFor("en").accountClaimCard(momentNow, commitment("Send the NDA", -2, "Carol Wagner"), true)
	second := momentCopyFor("en").accountClaimCard(momentNow, commitment("Send the quote", -2, "Carol Wagner"), true)
	if first.ClaimKey == second.ClaimKey {
		t.Errorf("both carry claim key %q; dismissing one would silence the other", first.ClaimKey)
	}
}

// A promise whose contact the caller may not name still belongs on the card —
// the account owes it either way. The sentence drops the name, never the
// promise.
func TestAPromiseWithNoNameableContactStillShows(t *testing.T) {
	anonymous := commitment("Send the report", -1, "")
	got := momentCopyFor("en").accountClaimCard(momentNow, anonymous, true)
	if got.Headline != "You owe them: Send the report" {
		t.Errorf("headline = %q, want the promise without a name", got.Headline)
	}
}

// An account task filed against no record offers no button rather than one
// that would land the reader nowhere.
func TestATaskLinkedToNothingOffersNoDestination(t *testing.T) {
	got := momentCopyFor("en").accountTaskCard(momentNow, task("Renew the certificate", -1), true)
	if got.RecommendedAction.State != commonapi.ContactMomentActionStateBlocked {
		t.Errorf("action state = %q, want blocked when there is no record to open",
			got.RecommendedAction.State)
	}
	if got.RecommendedAction.Destination != nil {
		t.Error("a blocked action must not carry a destination the reader cannot reach")
	}
}

// A task filed against a contact routes there, which is where the reader can
// see the conversation and act.
func TestATaskLinkedToAContactRoutesThere(t *testing.T) {
	contact := openapi_types.UUID(ids.NewV7())
	step := task("Send the plan", -1)
	step.LinkedContactId = &contact

	got := momentCopyFor("en").accountTaskCard(momentNow, step, true)

	if got.RecommendedAction.State != commonapi.ContactMomentActionStateAvailable {
		t.Fatalf("action state = %q, want available", got.RecommendedAction.State)
	}
	if got.RecommendedAction.Destination.EntityId == nil ||
		*got.RecommendedAction.Destination.EntityId != contact {
		t.Error("the action does not route to the contact the task is filed against")
	}
}

// The filing moment breaks ties between two promises sharing a due date, and
// the contact page ranks on it too. Dropping it on this page would make the
// same two promises rank differently depending on which record a reader came
// in through — which is the disagreement this card exists to remove.
func TestTwoPromisesDueTheSameDayRankByWhenTheyWerePromised(t *testing.T) {
	sameDay := 4
	older := task("Return the redlines", sameDay)
	newer := commitment("Send the quote", sameDay, "Carol Wagner")
	// The claim was promised yesterday; the task thirty days ago, which stepsOf
	// applies. The older promise leads.
	newer.OccurredAt = momentNow.AddDate(0, 0, -1)

	got := accountMomentOf(tasksOf(older), []contacts.CompanyCommitment{newer})

	if got.Headline != "You owe them: Return the redlines" {
		t.Errorf("headline = %q; of two promises due the same day the one promised first leads", got.Headline)
	}
}

// A task whose filing moment never reached the card ranked as unknown and lost
// every tie. The read hands the moments over beside the rows for this reason,
// so a task with no moment is the read failing rather than the data.
func TestATaskCarriesTheMomentItWasFiled(t *testing.T) {
	rows, filed := stepsOf(task("Return the redlines", 2))
	if len(filed) != len(rows) {
		t.Fatalf("%d tasks came back with %d filing moments; the two slices have to line up", len(rows), len(filed))
	}
	items := accountPromises(rows, filed, nil, time.UTC)
	if len(items) != 1 {
		t.Fatalf("built %d promises from one task", len(items))
	}
	if items[0].FiledAt.IsZero() {
		t.Error("the task's filing moment is zero, so it loses every tie-break it should win")
	}
}

// A promise the caller may not see must not read as an account with nothing
// outstanding. The read reports what it could not admit, and the page says so.
func TestAWithheldPromiseIsAdmittedRatherThanSilent(t *testing.T) {
	// The store reports incompleteness; this holds the contract that the page
	// turns it into a visible admission rather than dropping it.
	page := &companiesapi.Company360{}
	markAttentionWithheld(page)
	if page.AttentionWithheld == nil || !*page.AttentionWithheld {
		t.Error("a withheld promise left no mark; a silent card reads as 'this account owes nothing'")
	}
}

// A task with only a date is owed on the company's day, whichever zone it was
// picked in. Picked for 16 Nov in Los Angeles, it resolves to 07:59 UTC on the
// 17th. At 08:00 in Berlin it is on time by instant and late by date.
func TestADateOnlyTaskIsRankedByItsPickedDate(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	due := time.Date(2026, 11, 17, 7, 59, 59, 0, time.UTC)
	step := companiesapi.Company360NextStep{
		Subject: "Send the contract", DueAt: &due, DueHasTime: new(false),
		DueIntent: &commonapi.IntentTime{WallClock: "2026-11-16T23:59:59", Timezone: "America/Los_Angeles"},
	}
	now := time.Date(2026, 11, 17, 7, 0, 0, 0, time.UTC)
	items := accountPromises([]companiesapi.Company360NextStep{step}, nil, nil, berlin)
	if _, late := owedwork.MostRecentlySlipped(items, now); !late {
		t.Error("a task picked for the 16th is not late at 08:00 Berlin on the 17th")
	}
	items = accountPromises([]companiesapi.Company360NextStep{step}, nil, nil, time.FixedZone("Los Angeles", -8*3600))
	if _, late := owedwork.MostRecentlySlipped(items, now); late {
		t.Error("a task picked for the 16th is late at 23:00 Los Angeles on the 16th")
	}
}
