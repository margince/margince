// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/briefs"
	"github.com/margince/margince/backend/internal/compose/dealstatus"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy/langcopytest"
)

const morningBase = "https://crm.example"

var morningNow = time.Date(2026, 12, 14, 7, 0, 0, 0, time.UTC)

func morningDeal(name string, state crmcontracts.HomeDealRowState, sentence string, made time.Time) crmcontracts.HomeDealRow {
	return crmcontracts.HomeDealRow{
		Id: openapi_types.UUID(ids.NewV7()), Name: name, State: state, CountsForToday: true,
		ReaderRole: crmcontracts.HomeDealRowReaderRoleDealOwner,
		Sentence:   crmcontracts.HomeDealSentence{Text: sentence, MadeBy: crmcontracts.HomeDealSentenceMadeByRule, MadeAt: made},
		Contact:    &crmcontracts.HomeDealContact{Name: "Mira Keller"},
	}
}

func loadedHome(rows ...crmcontracts.HomeDealRow) crmcontracts.HomeDeals {
	loaded := crmcontracts.HomeSectionState{State: crmcontracts.HomeSectionStateStateLoaded}
	return crmcontracts.HomeDeals{Deals: rows, Sections: crmcontracts.HomeDealsSections{Deals: loaded, Leads: loaded, OtherWork: loaded, Meetings: loaded}}
}

// morningFrom renders the morning from Home's answer the way the send does.
func morningFrom(t *testing.T, home crmcontracts.HomeDeals, last *briefs.SubmittedMail, settings identity.Delivery, excluded map[ids.UUID]bool) (string, bool) {
	t.Helper()
	words := mailcopy.For("en")
	chosen := morningSelection{sectioned: true, zone: time.UTC, day: morningNow, seen: map[string]bool{}, excluded: excluded, last: last}
	chosen.appendHome(home, settings, morningBase, words)
	message, useful := chosen.finish(home, morningNow, settings, words)
	return message.Text, useful
}

func TestOneSuggestedDealAndNothingInActNowGivesAMailThatNamesThatCall(t *testing.T) {
	t.Parallel()
	suggested := morningDeal("Nordwind renewal", crmcontracts.HomeDealRowStateSuggested, "The buyer shows readiness to buy in 2 separate messages. A call is suggested.", morningNow)
	text, useful := morningFrom(t, loadedHome(suggested), nil, identity.Delivery{}, nil)
	if !useful {
		t.Fatal("a day with one suggested call was not worth a mail")
	}
	for _, want := range []string{"Nordwind renewal", "A call is suggested", "Margince suggests", "Mira Keller", "/#/home?deal=" + suggested.Id.String()} {
		if !strings.Contains(text, want) {
			t.Errorf("the mail does not carry %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, mailcopy.For("en").MorningQuiet) {
		t.Error("the mail called the day quiet while it names a suggested call")
	}
}

func TestActNowAndReviewAreSeparatedFromTheSuggestionAndTheRestIsCounted(t *testing.T) {
	t.Parallel()
	var rows []crmcontracts.HomeDealRow
	for i := range 6 {
		rows = append(rows, morningDeal(fmt.Sprintf("Act deal %d", i), crmcontracts.HomeDealRowStateActNow, "The buyer's request is due today.", morningNow))
	}
	rows = append(rows,
		morningDeal("Review deal", crmcontracts.HomeDealRowStateReview, "Review the message.", morningNow),
		morningDeal("Suggested deal", crmcontracts.HomeDealRowStateSuggested, "A call is suggested.", morningNow),
		morningDeal("Waiting deal", crmcontracts.HomeDealRowStateWaiting, "Waiting for the buyer.", morningNow))
	text, _ := morningFrom(t, loadedHome(rows...), nil, identity.Delivery{}, nil)
	if strings.Contains(text, "Waiting deal") {
		t.Error("a waiting deal is named in the mail")
	}
	if strings.Contains(text, "Review deal") {
		t.Error("the sixth obligation was named although the mail names five")
	}
	if !strings.Contains(text, "and 2 more deals on Home") {
		t.Errorf("the mail does not count the two obligations it left out:\n%s", text)
	}
	obligations, suggestion := strings.Index(text, "Deals that need you today"), strings.Index(text, "Margince suggests")
	if obligations < 0 || suggestion < obligations || strings.Index(text, "Suggested deal") < suggestion {
		t.Errorf("the suggestion is not apart from the obligations:\n%s", text)
	}
}

func submitted(rows ...crmcontracts.HomeDealRow) *briefs.SubmittedMail {
	last := &briefs.SubmittedMail{At: morningNow.Add(-24 * time.Hour), Decisions: map[string]string{}}
	for _, row := range rows {
		last.Decisions[row.Id.String()] = dealstatus.AdviceDecision(row)
	}
	return last
}

func TestAdviceTheLastMailCarriedIsMarkedUnchanged(t *testing.T) {
	t.Parallel()
	old := morningDeal("Old advice", crmcontracts.HomeDealRowStateActNow, "Your follow-up is overdue.", morningNow)
	fresh := morningDeal("Fresh advice", crmcontracts.HomeDealRowStateActNow, "The buyer's request is due today.", morningNow)
	text, _ := morningFrom(t, loadedHome(old, fresh), submitted(old), identity.Delivery{}, nil)
	unchanged := mailcopy.For("en").MorningUnchanged
	if got := strings.Count(text, unchanged); got != 1 {
		t.Fatalf("%d deals are marked %q, want only the old one:\n%s", got, unchanged, text)
	}
	if strings.Index(text, unchanged) < strings.Index(text, "Old advice") || strings.Index(text, unchanged) > strings.Index(text, "Fresh advice") {
		t.Errorf("the mark is not on the old advice:\n%s", text)
	}
}

// A deal whose day came round reads differently with no recomputation of its
// standing, so its sentence time is old while its advice is new.
func TestADealWhoseDayCameRoundIsNotMarkedUnchanged(t *testing.T) {
	t.Parallel()
	made := morningNow.Add(-72 * time.Hour)
	yesterday := morningDeal("Tomorrow's deal", crmcontracts.HomeDealRowStateScheduled, "Next date: tomorrow.", made)
	today := yesterday
	today.State, today.Sentence.Text = crmcontracts.HomeDealRowStateActNow, "Your follow-up is due today."
	text, _ := morningFrom(t, loadedHome(today), submitted(yesterday), identity.Delivery{}, nil)
	if strings.Contains(text, mailcopy.For("en").MorningUnchanged) {
		t.Errorf("advice that changed with the clock is marked unchanged:\n%s", text)
	}
}

func TestADealOnAnAccountTheReaderOwnsIsNotInThePersonalMail(t *testing.T) {
	t.Parallel()
	mine := morningDeal("My deal", crmcontracts.HomeDealRowStateActNow, "The buyer's request is due today.", morningNow)
	theirs := morningDeal("Colleague's deal", crmcontracts.HomeDealRowStateActNow, "The buyer's request is due today.", morningNow)
	theirs.ReaderRole = crmcontracts.HomeDealRowReaderRoleAccountOwner
	sibling := morningDeal("Colleague's suggestion", crmcontracts.HomeDealRowStateSuggested, "A call is suggested.", morningNow)
	sibling.ReaderRole = crmcontracts.HomeDealRowReaderRoleAccountOwner
	text, _ := morningFrom(t, loadedHome(theirs, sibling, mine), nil, identity.Delivery{}, nil)
	if !strings.Contains(text, "My deal") {
		t.Fatalf("the reader's own deal is missing:\n%s", text)
	}
	if strings.Contains(text, "Colleague's") {
		t.Errorf("a deal another seller owns is in the mail:\n%s", text)
	}
}

func TestADealWhoseTaskLeftTheSendBasisIsNotMailed(t *testing.T) {
	t.Parallel()
	task := ids.NewV7()
	row := morningDeal("Task deal", crmcontracts.HomeDealRowStateActNow, "An open task is due today.", morningNow)
	row.Action = &crmcontracts.HomeDealAction{Kind: crmcontracts.HomeDealActionKindOpenTask, TaskId: new(openapi_types.UUID(task))}
	text, _ := morningFrom(t, loadedHome(row), nil, identity.Delivery{}, map[ids.UUID]bool{task: true})
	if strings.Contains(text, "Task deal") {
		t.Errorf("a deal resting on an excluded task is in the mail:\n%s", text)
	}
}

func TestAQuietDayNamesTheNextPlannedReviewForAReaderWhoAskedForQuietDays(t *testing.T) {
	t.Parallel()
	waiting := morningDeal("Waiting deal", crmcontracts.HomeDealRowStateWaiting, "Waiting for the buyer.", morningNow)
	waiting.Due = &crmcontracts.HomeDealDue{At: morningNow.Add(48 * time.Hour), Owner: crmcontracts.HomeDealDueOwnerMargince}
	asked := true
	text, _ := morningFrom(t, loadedHome(waiting), nil, identity.Delivery{QuietDay: &asked}, nil)
	if !strings.Contains(text, "Next planned review:") {
		t.Errorf("the quiet mail does not name the next review:\n%s", text)
	}
	text, _ = morningFrom(t, loadedHome(waiting), nil, identity.Delivery{}, nil)
	if strings.Contains(text, "Next planned review:") {
		t.Error("a reader who did not ask for quiet days was told the next review")
	}
}

func TestADealWithNoPermittedChannelDoesNotCountForTheMail(t *testing.T) {
	t.Parallel()
	row := morningDeal("Unreachable deal", crmcontracts.HomeDealRowStateActNow, "The buyer's request is due today.", morningNow)
	row.CountsForToday = false
	text, useful := morningFrom(t, loadedHome(row), nil, identity.Delivery{}, nil)
	if useful || strings.Contains(text, "Unreachable deal") {
		t.Errorf("a deal that may be neither called nor mailed was mailed:\n%s", text)
	}
}

func TestADealTheSendBasisExcludedIsNotMailed(t *testing.T) {
	t.Parallel()
	row := morningDeal("Gone deal", crmcontracts.HomeDealRowStateActNow, "The buyer's request is due today.", morningNow)
	text, _ := morningFrom(t, loadedHome(row), nil, identity.Delivery{}, map[ids.UUID]bool{ids.UUID(row.Id): true})
	if strings.Contains(text, "Gone deal") {
		t.Errorf("a deal the basis excluded is in the mail:\n%s", text)
	}
}

// germanMorningFrom renders the morning from Home's answer for a German seller.
func germanMorningFrom(t *testing.T, home crmcontracts.HomeDeals) string {
	t.Helper()
	words := mailcopy.For("de")
	chosen := morningSelection{sectioned: true, zone: time.UTC, day: morningNow, seen: map[string]bool{}}
	chosen.appendHome(home, identity.Delivery{}, morningBase, words)
	message, _ := chosen.finish(home, morningNow, identity.Delivery{}, words)
	return message.Text
}

// englishFieldsIn lists the English catalog entries that German does not
// repeat word for word, so a German mail carrying one of them is English.
func englishFieldsIn(t *testing.T) []string {
	t.Helper()
	en, de := reflect.ValueOf(mailcopy.For("en")), reflect.ValueOf(mailcopy.For("de"))
	var out []string
	for i := range en.NumField() {
		field := en.Type().Field(i)
		if field.Type.Kind() != reflect.String || !field.IsExported() {
			continue
		}
		english := strings.TrimSpace(en.Field(i).String())
		if len(english) < 4 || english == strings.TrimSpace(de.Field(i).String()) {
			continue
		}
		out = append(out, english)
	}
	return out
}

func TestAGermanSellersMorningMailHasNoEnglishSentenceExceptTheBuyersWords(t *testing.T) {
	t.Parallel()
	now := morningNow
	loc := time.UTC
	due := now.AddDate(0, 0, 1)
	sentence := func(shown dealstatus.Shown, readiness int) string {
		return dealstatus.HomeSentence("de", now, loc, shown, readiness, false)
	}
	rows := []crmcontracts.HomeDealRow{
		morningDeal("Nordwind Erneuerung", crmcontracts.HomeDealRowStateActNow, sentence(dealstatus.Shown{State: dealstatus.StateActNow, DueAt: &due, Source: dealstatus.Source{Kind: dealstatus.SourceRequest}}, 0), now),
		morningDeal("Erle Rollout", crmcontracts.HomeDealRowStateReview, sentence(dealstatus.Shown{State: dealstatus.StateReview}, 0), now),
		morningDeal("Birch Angebot", crmcontracts.HomeDealRowStateSuggested, sentence(dealstatus.Shown{State: dealstatus.StateSuggested}, 2), now),
	}
	for i := range rows {
		if rows[i].State == crmcontracts.HomeDealRowStateActNow {
			rows[i].Due = &crmcontracts.HomeDealDue{At: due, HasTime: true, Owner: crmcontracts.HomeDealDueOwnerBuyer}
		}
	}
	// The buyer's own English words stay as written, in the one place the mail quotes them.
	rows[0].Contact = &crmcontracts.HomeDealContact{Name: "Mira Keller"}
	text := germanMorningFrom(t, loadedHome(rows...))
	words := mailcopy.For("de")
	for _, want := range []string{"Nordwind Erneuerung", words.MorningDeals, words.MorningSuggested, words.MorningBuyer + ": Mira Keller", words.MailDue, "Die Anfrage der Käuferseite", "Kaufbereitschaft", "Prüfe die Nachricht"} {
		if !strings.Contains(text, want) {
			t.Errorf("the German mail does not carry %q:\n%s", want, text)
		}
	}
	for _, english := range englishFieldsIn(t) {
		if strings.Contains(text, english) {
			t.Errorf("the German mail carries the English line %q:\n%s", english, text)
		}
	}
	for _, english := range []string{"The buyer's request", "A call is suggested", "Waiting for the buyer", "Review the message"} {
		if strings.Contains(text, english) {
			t.Errorf("the German mail carries the English sentence %q:\n%s", english, text)
		}
	}
}

// Every server-written sentence a German seller meets in the morning mail and
// in the Home reasons is German. The sources are the tables themselves, so a
// sentence added later is read without a new example.
func TestNoServerWrittenHomeSentenceStaysEnglishForAGermanSeller(t *testing.T) {
	t.Parallel()
	german, english := reflect.ValueOf(mailcopy.For("de")), reflect.ValueOf(mailcopy.For("en"))
	for i := range german.NumField() {
		field := german.Type().Field(i)
		if field.Type.Kind() != reflect.String || !field.IsExported() {
			continue
		}
		text := german.Field(i).String()
		if words := langcopytest.EnglishWordsIn(text); len(words) > 0 {
			t.Errorf("mail copy %s: %q holds the English %v", field.Name, text, words)
		}
		if text == english.Field(i).String() && len(text) > 12 && strings.Contains(text, " ") {
			t.Errorf("mail copy %s: the German is the English sentence %q", field.Name, text)
		}
	}
	for name, phrase := range workNextWords {
		if phrase.De == "" || phrase.De == phrase.En || len(langcopytest.EnglishWordsIn(phrase.De)) > 0 {
			t.Errorf("work-next reason %s: German %q", name, phrase.De)
		}
	}
	if nothingSlipsSummary.De == nothingSlipsSummary.En || len(langcopytest.EnglishWordsIn(nothingSlipsSummary.De)) > 0 {
		t.Errorf("the overnight line stays English: %q", nothingSlipsSummary.De)
	}
}

func TestEveryMorningMailStateReadsGermanForAGermanSeller(t *testing.T) {
	t.Parallel()
	now := morningNow
	var busy []crmcontracts.HomeDealRow
	for i := range 7 {
		busy = append(busy, morningDeal(fmt.Sprintf("Deal %d", i), crmcontracts.HomeDealRowStateActNow,
			dealstatus.HomeSentence("de", now, time.UTC, dealstatus.Shown{State: dealstatus.StateActNow}, 0, false), now))
	}
	for _, state := range []struct {
		row   crmcontracts.HomeDealRowState
		shown dealstatus.State
	}{
		{crmcontracts.HomeDealRowStateReview, dealstatus.StateReview},
		{crmcontracts.HomeDealRowStateSuggested, dealstatus.StateSuggested},
		{crmcontracts.HomeDealRowStateSuggested, dealstatus.StateSuggested},
	} {
		busy = append(busy, morningDeal("Mehr "+string(state.row), state.row,
			dealstatus.HomeSentence("de", now, time.UTC, dealstatus.Shown{State: state.shown}, 2, false), now))
	}
	waiting := morningDeal("Wartender Deal", crmcontracts.HomeDealRowStateWaiting,
		dealstatus.HomeSentence("de", now, time.UTC, dealstatus.Shown{State: dealstatus.StateWaiting}, 0, false), now)
	waiting.Due = &crmcontracts.HomeDealDue{At: now.Add(48 * time.Hour), Owner: crmcontracts.HomeDealDueOwnerMargince}
	asked := true
	scenarios := map[string]struct {
		home     crmcontracts.HomeDeals
		last     *briefs.SubmittedMail
		delivery identity.Delivery
	}{
		"a busy day with more deals than the mail names": {home: loadedHome(busy...)},
		"a busy day whose advice the last mail carried":  {home: loadedHome(busy...), last: submitted(busy...)},
		"a quiet day for a reader who asked for it":      {home: loadedHome(waiting), delivery: identity.Delivery{QuietDay: &asked}},
		"an empty day": {home: loadedHome()},
	}
	for name, scenario := range scenarios {
		words := mailcopy.For("de")
		chosen := morningSelection{sectioned: true, zone: time.UTC, day: now, seen: map[string]bool{}, last: scenario.last}
		chosen.appendHome(scenario.home, scenario.delivery, morningBase, words)
		message, _ := chosen.finish(scenario.home, now, scenario.delivery, words)
		if words := langcopytest.EnglishWordsIn(message.Text); len(words) > 0 {
			t.Errorf("%s: the German mail holds the English %v:\n%s", name, words, message.Text)
		}
	}
}

func TestAMorningWithOnlyDueLeadsIsWorthAMailAndNamesThem(t *testing.T) {
	t.Parallel()
	company := "Peltier"
	home := loadedHome()
	home.Leads.Rows = []crmcontracts.HomeLeadRow{{Id: openapi_types.UUID(ids.NewV7()), Name: "Anna Weber", Company: &company}}
	text, useful := morningFrom(t, home, nil, identity.Delivery{}, nil)
	if !useful {
		t.Fatal("a day with one due lead was not worth a mail")
	}
	for _, want := range []string{mailcopy.For("en").MorningLeads, "Anna Weber", "Peltier", "/#/leads/" + home.Leads.Rows[0].Id.String()} {
		if !strings.Contains(text, want) {
			t.Errorf("the mail does not carry %q:\n%s", want, text)
		}
	}
}

func TestAHomeWhoseLeadsSectionFailedIsNotComplete(t *testing.T) {
	t.Parallel()
	home := loadedHome()
	home.Sections.Leads = crmcontracts.HomeSectionState{State: crmcontracts.HomeSectionStateStateFailed}
	if homeSectionsLoaded(home.Sections) {
		t.Fatal("a failed leads section counted as a complete read")
	}
}

func TestAMorningWithSevenDueLeadsNamesFiveAndCountsTwo(t *testing.T) {
	t.Parallel()
	home := loadedHome()
	for i := range 7 {
		home.Leads.Rows = append(home.Leads.Rows, crmcontracts.HomeLeadRow{Id: openapi_types.UUID(ids.NewV7()), Name: fmt.Sprintf("Lead number %d", i)})
	}
	text, _ := morningFrom(t, home, nil, identity.Delivery{}, nil)
	if got := strings.Count(text, "Lead number"); got != morningDealLines {
		t.Errorf("the mail names %d leads, want %d:\n%s", got, morningDealLines, text)
	}
	if want := fmt.Sprintf(mailcopy.For("en").MorningMoreLeads, 2); !strings.Contains(text, want) {
		t.Errorf("the mail does not say %q:\n%s", want, text)
	}
}

func TestAMorningLeavesOutALeadTheSendExcludedAndCountsWithoutIt(t *testing.T) {
	t.Parallel()
	home := loadedHome()
	for i := range 6 {
		home.Leads.Rows = append(home.Leads.Rows, crmcontracts.HomeLeadRow{Id: openapi_types.UUID(ids.NewV7()), Name: fmt.Sprintf("Lead number %d", i)})
	}
	text, _ := morningFrom(t, home, nil, identity.Delivery{}, map[ids.UUID]bool{ids.UUID(home.Leads.Rows[0].Id): true})
	if strings.Contains(text, "Lead number 0") || strings.Count(text, "Lead number") != morningDealLines {
		t.Errorf("the mail does not name the five leads left:\n%s", text)
	}
	if rest := fmt.Sprintf(mailcopy.For("en").MorningMoreLeads, 1); strings.Contains(text, rest) {
		t.Errorf("the mail still counts the lead it left out:\n%s", text)
	}

	home.Leads.Rows = home.Leads.Rows[:1]
	text, _ = morningFrom(t, home, nil, identity.Delivery{}, map[ids.UUID]bool{ids.UUID(home.Leads.Rows[0].Id): true})
	if strings.Contains(text, mailcopy.For("en").MorningLeads) {
		t.Errorf("the mail heads an empty list of leads:\n%s", text)
	}
}
