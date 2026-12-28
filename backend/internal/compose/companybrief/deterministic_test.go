// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package companybrief

// The deterministic floor's branches. It is the brief every deployment gets,
// so what it says — and refuses to say — is worth pinning line by line.

import (
	"strings"
	"testing"
	"time"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
)

func briefLines(sentences []Sentence) string {
	var out strings.Builder
	for _, sentence := range sentences {
		out.WriteString(sentence.Text)
		out.WriteString(" ")
	}
	return out.String()
}

func TestDeterministicOpensWithWhatTheAccountIs(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name: "Brandt Automotive GmbH", Industry: "Automotive", SizeBand: "201-500",
	}, "en"))
	for _, want := range []string{"Brandt Automotive GmbH", "Automotive", "201-500"} {
		if !strings.Contains(text, want) {
			t.Errorf("the identity line omits %q: %q", want, text)
		}
	}
	// No contacts, so no score: a strength figure with no contact behind it
	// is a number the reader cannot act on.
	if strings.Contains(text, "Relationship strength") {
		t.Errorf("reported a strength for an account with no known contact: %q", text)
	}
}

// A field the account does not carry is absent, never guessed — the same
// evidence-or-omit rule the record page follows.
func TestDeterministicOmitsWhatTheAccountDoesNotCarry(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{Name: "Acme"}, "en"))
	if strings.TrimSpace(text) != "Acme." {
		t.Errorf("an account with only a name produced %q", text)
	}
}

func TestDeterministicNamesEveryStalledDeal(t *testing.T) {
	in := Input{
		Name: "Acme",
		OpenDeals: []DealIn{
			{ID: "d-1", Name: "Fleet retrofit", AmountMinor: 100_000, Currency: "EUR", Stalled: true},
			{ID: "d-2", Name: "Depot pilot", AmountMinor: 50_000, Currency: "EUR"},
			{ID: "d-3", Name: "Spare parts", AmountMinor: 25_000, Currency: "EUR", Stalled: true},
		},
	}
	sentences := Deterministic(briefCompanyID, in, "en")
	text := briefLines(sentences)
	for _, want := range []string{"Fleet retrofit", "Spare parts"} {
		if !strings.Contains(text, want) {
			t.Errorf("no stalled sentence names %q: %q", want, text)
		}
	}
	if strings.Contains(text, "Depot pilot is stalled") {
		t.Errorf("a deal that is not stalled was named as stalled: %q", text)
	}
	// One sentence per stalled deal, each citing only its own deal: the reader
	// opens the one they mean rather than picking between chips hanging off a
	// joined list.
	stalled := map[string]bool{}
	for _, sentence := range sentences {
		if !strings.Contains(sentence.Text, "is stalled") {
			continue
		}
		if len(sentence.Evidence) != 1 {
			t.Fatalf("stalled sentence %q cites %d records, want the one it is about",
				sentence.Text, len(sentence.Evidence))
		}
		stalled[sentence.Evidence[0].EntityID] = true
	}
	if !stalled["d-1"] || !stalled["d-3"] {
		t.Errorf("the stalled deals cited are %v, want d-1 and d-3", stalled)
	}
	if stalled["d-2"] {
		t.Error("a stalled sentence cites the deal that is not stalled")
	}
}

// A pipeline sentence reports the account's money and cites the ONE deal the
// list leads with: it names no deal, so it needs somewhere for the reader to
// start, and citing all of them rendered as chips nobody could tell apart.
func TestDeterministicPipelineCitesTheLeadingOpenDeal(t *testing.T) {
	sentences := Deterministic(briefCompanyID, Input{
		Name: "Acme",
		OpenDeals: []DealIn{
			{ID: "d-1", Name: "A", AmountMinor: 400_000, Currency: "EUR"},
			{ID: "d-2", Name: "B", AmountMinor: 100_000, Currency: "EUR"},
		},
		WonLifetime: 1_200_000,
		WonCurrency: "EUR",
		LostCount:   new(3),
	}, "en")
	var pipeline *Sentence
	for i := range sentences {
		if strings.Contains(sentences[i].Text, "open deal") {
			pipeline = &sentences[i]
		}
	}
	if pipeline == nil {
		t.Fatalf("no pipeline sentence: %q", briefLines(sentences))
	}
	if !strings.Contains(pipeline.Text, "5,000.00 EUR") {
		t.Errorf("the pipeline total is wrong: %q", pipeline.Text)
	}
	if !strings.Contains(pipeline.Text, "12,000.00 EUR won") {
		t.Errorf("the lifetime won figure is missing: %q", pipeline.Text)
	}
	if len(pipeline.Evidence) != 1 || pipeline.Evidence[0].EntityID != "d-1" {
		t.Errorf("the pipeline sentence cites %+v, want only the deal the list leads with", pipeline.Evidence)
	}
}

// An activity with no subject still reports the contact — the kind and the
// date are the facts; inventing a subject would not be.
func TestDeterministicLastTouchSurvivesAMissingSubject(t *testing.T) {
	withSubject := briefLines(Deterministic(briefCompanyID, Input{
		Name:        "Acme",
		LastContact: &ActIn{ID: "a-1", Kind: "call", Subject: "Pricing", At: "2026-07-10T09:00:00Z"},
	}, "en"))
	if !strings.Contains(withSubject, `“Pricing”`) {
		t.Errorf("the subject is not quoted as theirs: %q", withSubject)
	}

	without := briefLines(Deterministic(briefCompanyID, Input{
		Name:        "Acme",
		LastContact: &ActIn{ID: "a-1", Kind: "call", At: "2026-07-10T09:00:00Z"},
	}, "en"))
	if !strings.Contains(without, "call") {
		t.Errorf("a subjectless activity lost its kind: %q", without)
	}
	if strings.Contains(without, `""`) {
		t.Errorf("a subjectless activity rendered an empty quote: %q", without)
	}
}

// A last contact known only by its date is told as that date, never dropped
// and never as the noon it is stored at.
func TestALastContactOnADayIsToldByItsDate(t *testing.T) {
	var in Input
	foldLastContact(companiesapi.Company360{LastContact: &companiesapi.Company360LastContact{
		Kind: companiesapi.Company360LastContactKindCall, At: time.Date(2026, 7, 10, 12, 0, 0, 0, time.UTC),
		OccurredPrecision: commonapi.OccurredPrecisionOccurredPrecisionDay,
	}}, &in)
	if in.LastContact == nil || in.LastContact.At != "2026-07-10" {
		t.Fatalf("the last contact folds as %+v, want 2026-07-10", in.LastContact)
	}
	if line := lastTouchLine(*in.LastContact, companyPhrasesFor("en")); !strings.Contains(line, "10") {
		t.Errorf("the day's date was dropped from %q", line)
	}
}

func TestDeterministicReportsOpenTasks(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name: "Acme",
		OpenTasks: []TaskIn{
			{ID: "t-1", Name: "Send the paperwork"},
			{ID: "t-2", Name: "Book the walkthrough"},
		},
	}, "en"))
	if !strings.Contains(text, "2 open task") {
		t.Errorf("the task count is missing: %q", text)
	}
	if !strings.Contains(text, "Send the paperwork") {
		t.Errorf("the first task is not named: %q", text)
	}
}

// Minor units from different currencies do not add up to money in either of
// them, and labelling the sum with whichever deal came first states it as a
// fact. A mixed-currency account gets the count and no total.
func TestDeterministicRefusesToTotalAcrossCurrencies(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name: "Acme",
		OpenDeals: []DealIn{
			{ID: "d-1", Name: "EU deal", AmountMinor: 400_000, Currency: "EUR"},
			{ID: "d-2", Name: "US deal", AmountMinor: 100_000, Currency: "USD"},
		},
	}, "en"))
	if !strings.Contains(text, "2 open deal") {
		t.Errorf("the deal count is missing: %q", text)
	}
	if strings.Contains(text, "worth about") {
		t.Errorf("summed across currencies: %q", text)
	}
	for _, currency := range []string{"EUR", "USD"} {
		if strings.Contains(text, currency) {
			t.Errorf("named %s on a mixed-currency account: %q", currency, text)
		}
	}
}

// An amountless deal contributes no money and no currency, so it never turns
// a single-currency account into a mixed one.
func TestDeterministicTotalsPastAnAmountlessDeal(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name: "Acme",
		OpenDeals: []DealIn{
			{ID: "d-1", Name: "Priced", AmountMinor: 400_000, Currency: "EUR"},
			{ID: "d-2", Name: "Not priced yet"},
		},
	}, "en"))
	if !strings.Contains(text, "4,000.00 EUR") {
		t.Errorf("the priced deal's total is missing: %q", text)
	}
}

// An amount whose currency nobody recorded cannot be added to anything:
// folded into a later deal's total it would be reported as that currency.
func TestDeterministicRefusesATotalWithAnUnknownCurrency(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name: "Acme",
		OpenDeals: []DealIn{
			{ID: "d-1", Name: "Currency missing", AmountMinor: 100_000},
			{ID: "d-2", Name: "EU deal", AmountMinor: 400_000, Currency: "EUR"},
		},
	}, "en"))
	if strings.Contains(text, "EUR") {
		t.Errorf("reported an unknown-currency amount as EUR: %q", text)
	}
	if strings.Contains(text, "worth about") {
		t.Errorf("totalled past an amount with no currency: %q", text)
	}
}

// The won total is converted to the workspace base at each deal's frozen
// close-time rate, so it has no relation to whatever the open deals are
// priced in. Labelling it with the open currency reports a real figure under
// the wrong unit.
func TestDeterministicLabelsTheWonTotalWithItsOwnCurrency(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name:        "Acme",
		OpenDeals:   []DealIn{{ID: "d-1", Name: "US deal", AmountMinor: 100_000, Currency: "USD"}},
		WonLifetime: 1_200_000,
		WonCurrency: "EUR",
	}, "en"))
	if !strings.Contains(text, "12,000.00 EUR won") {
		t.Errorf("the won total is not in its own currency: %q", text)
	}
	if strings.Contains(text, "12,000.00 USD") {
		t.Errorf("the won total was labelled with the open deals' currency: %q", text)
	}
}

// A won total with no currency is not reported at all: the figure alone is
// not money.
func TestDeterministicOmitsAWonTotalWithNoCurrency(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name:        "Acme",
		OpenDeals:   []DealIn{{ID: "d-1", Name: "A", AmountMinor: 100_000, Currency: "EUR"}},
		WonLifetime: 1_200_000,
	}, "en"))
	if strings.Contains(text, "won to date") {
		t.Errorf("reported a won total with no currency: %q", text)
	}
}

// The floor's prose is read by a salesperson, so it has to read like prose.
// "Last contact was a email" is the register this whole surface is leaving
// behind, and the activity kinds that reach it include three vowel-initial
// ones (email, and any future kind spelled the same way).
func TestTheLastContactLineAgreesWithItsArticle(t *testing.T) {
	for kind, want := range map[string]string{
		"email":   "Last contact was an email",
		"call":    "Last contact was a call",
		"meeting": "Last contact was a meeting",
		"note":    "Last contact was a note",
	} {
		got := lastTouchLine(ActIn{Kind: kind}, companyPhrasesFor("en"))
		if !strings.HasPrefix(got, want) {
			t.Errorf("a %q renders %q, want it to start %q", kind, got, want)
		}
	}
}

// A stored value that is nothing but punctuation reduces to nothing, and
// "What they sell: ." says less than saying nothing.
func TestProfileLinesSkipAStatementThatIsOnlyPunctuation(t *testing.T) {
	in := Input{
		Name: "Acme",
		Profile: []ProfileIn{
			{Field: "offer_summary", Value: " ,; "},
			{Field: "icp", Value: "Mittelstand"},
		},
	}
	lines := profileLines(in, accountEvidence("company-1"), companyPhrasesFor("en"))
	if len(lines) != 1 {
		t.Fatalf("lines = %+v, want the one statement that says something", lines)
	}
	if !strings.Contains(lines[0].Text, "Mittelstand") {
		t.Errorf("line = %q, want the real statement", lines[0].Text)
	}
}

// A note written after the last call is the newest row on the timeline. It is
// still not contact, so the sentence names the row the page's tile names.
func TestDeterministicLastContactSkipsANewerNote(t *testing.T) {
	text := briefLines(Deterministic(briefCompanyID, Input{
		Name: "Acme",
		Recent: []ActIn{
			{ID: "n-1", Kind: "note", Subject: "No reply after two chasers", At: "2026-07-12T09:00:00Z"},
		},
		LastContact: &ActIn{ID: "c-1", Kind: "call", Subject: "Pricing", At: "2026-07-10T09:00:00Z"},
	}, "en"))
	if strings.Contains(text, "chasers") {
		t.Errorf("a note was reported as the last contact: %q", text)
	}
	if !strings.Contains(text, `“Pricing”`) {
		t.Errorf("the call the tile names is missing: %q", text)
	}

	none := briefLines(Deterministic(briefCompanyID, Input{
		Name:   "Acme",
		Recent: []ActIn{{ID: "n-1", Kind: "note", Subject: "Internal", At: "2026-07-12T09:00:00Z"}},
	}, "en"))
	if strings.Contains(none, "Internal") {
		t.Errorf("an account with only a note was given a last contact: %q", none)
	}
}

// The last contact can sit outside Recent, so a reader who may see it and one
// who may not can hold the same Recent rows. Their briefs must not share a
// cache entry.
func TestFingerprintSeparatesReadersWhoSeeDifferentLastContacts(t *testing.T) {
	seen := Input{Name: "Acme", LastContact: &ActIn{ID: "c-1", Kind: "call", Subject: "Pricing", At: "2026-07-10T09:00:00Z"}}
	unseen := Input{Name: "Acme"}
	a, err := Fingerprint(seen, "r1", "en")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Fingerprint(unseen, "r1", "en")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatalf("a brief naming a last contact shares its fingerprint with one that cannot see it")
	}
}
