// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// testYear is the year every fixture below sits in — the rules are about
// relative dates, so the year itself carries nothing.
const testYear = 2026

func at(m time.Month, d int) time.Time {
	return time.Date(testYear, m, d, 12, 0, 0, 0, time.UTC)
}

// A deal with nothing wrong with it. Every case below varies ONE field, so what
// a case proves is that field.
func healthy() Subject {
	return Subject{
		DealID:         "d1",
		Owner:          "u1",
		AmountMinor:    new(int64(500_000)),
		Currency:       "EUR",
		ExpectedClose:  new(at(time.June, 30)),
		WinProbability: 90, Likely: true,
		StageName:        "Negotiation",
		Viability:        &SubjectViability{Outcome: viability.OutcomeEligible},
		HasNextStep:      true,
		HasEconomicBuyer: true,
	}
}

// ask runs one rule by type, so a case names the rule it is about.
func ask(t *testing.T, ruleType string, asOf time.Time, s Subject, cfg Config) *Finding {
	t.Helper()
	for _, rule := range Rules() {
		if rule.Type == ruleType {
			return rule.Ask(asOf, s, cfg)
		}
	}
	t.Fatalf("no rule mints %q — the type and the rule are one-to-one", ruleType)
	return nil
}

// Every rule, with an admitting case and a refusing one.
//
// Both halves, always. A rule tested only on the case it fires for passes
// identically when it fires for EVERYTHING, and a pass that flags every deal is
// worse than one that flags none: it trains the reader to dismiss.
func TestEveryRuleAdmitsAndRefuses(t *testing.T) {
	t.Parallel()
	cfg := DefaultConfig()
	asOf := at(time.May, 14)

	for _, tc := range []struct {
		ruleType string
		// fires is a deal the rule should notice.
		fires func(Subject) Subject
		// quiet is a deal it should say nothing about, beyond the healthy one.
		quiet func(Subject) Subject
	}{
		{
			ruleType: TypeClosePast,
			fires:    func(s Subject) Subject { s.ExpectedClose = new(at(time.April, 30)); return s },
			// Due today has not gone by: the boundary a `<=` would get wrong.
			quiet: func(s Subject) Subject { s.ExpectedClose = new(at(time.May, 14)); return s },
		},
		{
			ruleType: TypeCloseUnconfirmed,
			fires:    func(s Subject) Subject { s.CloseProvisional = true; return s },
			// Provisional but not committed: the forecast does not rest on it.
			quiet: func(s Subject) Subject {
				s.CloseProvisional, s.Likely = true, false
				return s
			},
		},
		{
			ruleType: TypeClosePushed,
			fires:    func(s Subject) Subject { s.CloseDatePushes = 3; return s },
			// Exactly at the threshold is within it.
			quiet: func(s Subject) Subject { s.CloseDatePushes = 2; return s },
		},
		{
			ruleType: TypeAmountVsOffer,
			fires:    func(s Subject) Subject { s.OfferNetMinor = new(int64(300_000)); return s },
			// A gap below materiality is rounding somewhere, and a finding
			// about it costs a contact's morning to dismiss.
			quiet: func(s Subject) Subject { s.OfferNetMinor = new(int64(499_990)); return s },
		},
		{
			ruleType: TypeAmountVsContract,
			fires:    func(s Subject) Subject { s.ContractTotalMinor = new(int64(200_000)); return s },
			// No contract is not a disagreement with one.
			quiet: func(s Subject) Subject { s.ContractTotalMinor = nil; return s },
		},
		{
			ruleType: TypeNoNextStep,
			fires: func(s Subject) Subject {
				s.HasNextStep, s.Viability = false, unsupportedFor(viability.ReasonNoNextStep)
				return s
			},
			// No next step on a deal nobody is forecasting is not a finding.
			quiet: func(s Subject) Subject { s.HasNextStep, s.Likely = false, false; return s },
		},
		{
			ruleType: TypeNoEconomicBuyer,
			fires:    func(s Subject) Subject { s.HasEconomicBuyer = false; return s },
			quiet:    func(s Subject) Subject { s.HasEconomicBuyer, s.Likely = false, false; return s },
		},
		{
			ruleType: TypeCommitUnpriced,
			fires: func(s Subject) Subject {
				s.AmountMinor, s.Currency = nil, ""
				return s
			},
			quiet: func(s Subject) Subject {
				s.AmountMinor, s.Currency, s.Likely = nil, "", false
				return s
			},
		},
		{
			ruleType: TypeStageExitUnmet,
			fires:    func(s Subject) Subject { s.UnmetExitCriteria = 1; return s },
			// A deal at the start of its stage has met nothing yet.
			quiet: func(s Subject) Subject { s.UnmetExitCriteria, s.Likely = 1, false; return s },
		},
		{
			ruleType: TypeDealUndecided,
			fires: func(s Subject) Subject {
				s.Undecided = &Undecided{Reason: UndecidedColdOutreach, Days: 61}
				return s
			},
			quiet: func(s Subject) Subject { s.Undecided = &Undecided{}; return s },
		},
	} {
		t.Run(tc.ruleType, func(t *testing.T) {
			t.Parallel()
			if got := ask(t, tc.ruleType, asOf, tc.fires(healthy()), cfg); got == nil {
				t.Error("the rule said nothing about a deal it exists to notice")
			} else if got.Type != tc.ruleType {
				t.Errorf("the rule minted type %q, want %q — a rule that mints two types "+
					"gives one finding two identities", got.Type, tc.ruleType)
			}
			if got := ask(t, tc.ruleType, asOf, tc.quiet(healthy()), cfg); got != nil {
				t.Errorf("the rule flagged a deal it should be quiet about: %+v — a pass "+
					"that flags everything trains the reader to dismiss it", got)
			}
			if got := ask(t, tc.ruleType, asOf, healthy(), cfg); got != nil {
				t.Errorf("the rule flagged a healthy deal: %+v", got)
			}
		})
	}
}

// The identity is the type and the record, never the value.
//
// Keyed on the value, a close date that moved twice would be three exceptions
// and somebody would resolve the same finding three times.
func TestTheIdentityIgnoresTheObservedValue(t *testing.T) {
	t.Parallel()
	first := Finding{
		Type: TypeClosePast, SubjectID: "d1",
		Observed: map[string]any{"as_of": "2026-05-14"},
	}
	second := Finding{
		Type: TypeClosePast, SubjectID: "d1",
		Observed: map[string]any{"as_of": "2026-06-14"},
	}
	if LogicalKey(first) != LogicalKey(second) {
		t.Errorf("the same finding on two nights got two identities (%q, %q) — somebody "+
			"would resolve it twice", LogicalKey(first), LogicalKey(second))
	}
	// The admitting half: two DIFFERENT findings must not share one identity,
	// or resolving one silences the other.
	other := Finding{Type: TypeBuyerSilent, SubjectID: "d1"}
	if LogicalKey(first) == LogicalKey(other) {
		t.Error("two different exception types share one identity — resolving one would silence the other")
	}
	elsewhere := Finding{Type: TypeClosePast, SubjectID: "d2"}
	if LogicalKey(first) == LogicalKey(elsewhere) {
		t.Error("the same finding on two deals shares one identity")
	}
}

// A rule whose slots quote the deal's amount, or a total that differs from it
// only by the masked gap, is in DealAmountTypes. The list read withholds those
// slots from a masked reader by type, so a missing type would print the figure.
// A listed type that quotes no money is a stale entry and fails too.
func TestEveryRuleQuotingMoneyIsADealAmountType(t *testing.T) {
	t.Parallel()
	loaded := healthy()
	loaded.AmountMinor = new(int64(987_654_321))
	loaded.ExpectedClose = new(at(time.April, 30))
	loaded.CloseProvisional = true
	loaded.CloseDatePushes = 5
	loaded.Viability = reviewRequired()
	loaded.HasNextStep, loaded.HasEconomicBuyer = false, false
	loaded.OfferNetMinor = new(int64(123_456_789))
	loaded.ContractTotalMinor = new(int64(234_567_891))
	money := map[int64]bool{
		*loaded.AmountMinor: true, *loaded.OfferNetMinor: true, *loaded.ContractTotalMinor: true,
	}

	quoting := map[string]bool{}
	for _, rule := range Rules() {
		found := rule.Ask(at(time.May, 14), loaded, DefaultConfig())
		if found == nil {
			continue
		}
		for _, slots := range []map[string]any{found.Claim, found.Observed} {
			for _, value := range slots {
				if figure, isMoney := value.(int64); isMoney && money[figure] {
					quoting[found.Type] = true
				}
			}
		}
	}
	listed := map[string]bool{}
	for _, kind := range DealAmountTypes() {
		listed[kind] = true
		if !quoting[kind] {
			t.Errorf("%s is listed in DealAmountTypes but quotes no deal money", kind)
		}
	}
	for kind := range quoting {
		if !listed[kind] {
			t.Errorf("%s quotes deal money in its slots but is not in DealAmountTypes — "+
				"a reader under a mask on deal.amount_minor would read the figure", kind)
		}
	}
}

// The claim and the observed value hold structured values only. A frozen copy
// of a protected sentence outlives the protection on its source, which is how
// narrowing after birth stops being privacy.
func TestNoRuleCopiesFreeTextIntoAFinding(t *testing.T) {
	t.Parallel()
	cfg := DefaultConfig()
	asOf := at(time.May, 14)

	// A deal whose every text field carries something a rule could be tempted
	// to quote back.
	loaded := healthy()
	loaded.HasNextStep = true
	loaded.StageName = "Negotiation — blocked on legal review of clause 7"
	loaded.ExpectedClose = new(at(time.April, 30))
	loaded.CloseProvisional = true
	loaded.CloseDatePushes = 5
	loaded.Viability = reviewRequired()
	loaded.HasEconomicBuyer = false
	loaded.OfferNetMinor = new(int64(100_000))
	loaded.ContractTotalMinor = new(int64(90_000))

	for _, rule := range Rules() {
		found := rule.Ask(asOf, loaded, cfg)
		if found == nil {
			continue
		}
		for slot, values := range map[string]map[string]any{
			"claim": found.Claim, "observed": found.Observed,
		} {
			for key, value := range values {
				text, isText := value.(string)
				if !isText {
					continue
				}
				if text == loaded.StageName {
					t.Errorf("%s copied the deal's free text into %s[%q]: %q — a frozen "+
						"copy of a protected sentence outlives the protection on its source",
						rule.Type, slot, key, text)
				}
			}
		}
	}
}

// unsupportedFor is the assessment of a deal the customer talks about that
// lacks what the reasons name.
func unsupportedFor(reasons ...viability.Reason) *SubjectViability {
	return &SubjectViability{Outcome: viability.OutcomeUnsupported, Reasons: reasons}
}

// reviewRequired is the assessment of a deal whose customer went silent.
func reviewRequired() *SubjectViability {
	return &SubjectViability{
		Outcome:    viability.OutcomeReviewRequired,
		Reasons:    []viability.Reason{viability.ReasonCustomerSilent, viability.ReasonCloseDateUnsupported},
		SilentDays: 196,
	}
}

// A retired type keeps its stored findings and no rule raises it again, even
// on a deal the customer stopped answering.
func TestNoRuleRaisesARetiredType(t *testing.T) {
	t.Parallel()
	silent := healthy()
	silent.Viability = reviewRequired()
	for _, rule := range Rules() {
		if rule.Type == TypeDealViability || rule.Type == TypeBuyerSilent {
			t.Errorf("rule %s asks a retired question", rule.Type)
		}
		if found := rule.Ask(at(time.May, 14), silent, DefaultConfig()); found != nil &&
			(found.Type == TypeDealViability || found.Type == TypeBuyerSilent) {
			t.Errorf("rule %s raised a retired %s finding", rule.Type, found.Type)
		}
	}
}

// 23:00 UTC on 14 May is already 15 May in Auckland, so a deal due on the 14th
// has gone by there and has not in UTC.
func TestClosePastReadsTheDayInTheInstallationZone(t *testing.T) {
	t.Parallel()
	auckland, err := time.LoadLocation("Pacific/Auckland")
	if err != nil {
		t.Fatalf("loading the zone: %v", err)
	}
	asOf := time.Date(testYear, time.May, 14, 23, 0, 0, 0, time.UTC)
	due := healthy()
	due.ExpectedClose = new(at(time.May, 14))
	if got := ask(t, TypeClosePast, asOf, due, DefaultConfig()); got != nil {
		t.Errorf("with no zone the 14th is still today, got %+v", got)
	}
	due.Zone = auckland
	if got := ask(t, TypeClosePast, asOf, due, DefaultConfig()); got == nil {
		t.Error("in Auckland the 14th is over, and the rule stayed quiet")
	}
}

// 03:00 UTC on 15 May is still the evening of the 14th in Los Angeles.
// A deal due on the 14th is due today there and already past in UTC.
func TestClosePastReadsTheDayWestOfUTC(t *testing.T) {
	t.Parallel()
	losAngeles, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatalf("loading the zone: %v", err)
	}
	asOf := time.Date(testYear, time.May, 15, 3, 0, 0, 0, time.UTC)
	due := healthy()
	due.ExpectedClose = new(at(time.May, 14))
	if got := ask(t, TypeClosePast, asOf, due, DefaultConfig()); got == nil {
		t.Error("in UTC the 14th is over, and the rule stayed quiet")
	}
	due.Zone = losAngeles
	if got := ask(t, TypeClosePast, asOf, due, DefaultConfig()); got != nil {
		t.Errorf("in Los Angeles the 14th is still today, got %+v", got)
	}
}

// The deal's value has no tax, so an offer is compared by its net. A deal that
// equals the offer's net raises nothing, and one that differs by a real amount
// still does.
func TestAnOfferIsComparedWithoutTax(t *testing.T) {
	t.Parallel()
	cfg := DefaultConfig()
	deal := healthy()
	deal.AmountMinor = new(int64(1_000_000))

	deal.OfferNetMinor = new(int64(1_000_000))
	if f := ask(t, TypeAmountVsOffer, at(time.May, 14), deal, cfg); f != nil {
		t.Errorf("a deal equal to its offer's net raised %+v", f)
	}

	deal.OfferNetMinor = new(int64(1_200_000))
	f := ask(t, TypeAmountVsOffer, at(time.May, 14), deal, cfg)
	if f == nil || f.AffectedMinor == nil || *f.AffectedMinor != 200_000 {
		t.Fatalf("a deal 200000 under its offer's net raised %+v, want a finding with that gap", f)
	}
	if f.Observed["offer_net"] != int64(1_200_000) {
		t.Errorf("observed = %v, want the offer's net under offer_net", f.Observed)
	}
}

func TestAPartlyMetStageIsAskedAboutBeforeTheDealIsLikely(t *testing.T) {
	ask := stageExitUnmet().Ask
	for name, c := range map[string]struct {
		met, unmet int
		asks       bool
	}{
		"nothing met yet":     {met: 0, unmet: 2},
		"one of two met":      {met: 1, unmet: 1, asks: true},
		"every criterion met": {met: 2, unmet: 0},
	} {
		subject := Subject{DealID: "d", MetExitCriteria: c.met, UnmetExitCriteria: c.unmet}
		if got := ask(time.Time{}, subject, DefaultConfig()) != nil; got != c.asks {
			t.Errorf("%s: asks = %t, want %t", name, got, c.asks)
		}
	}
}
