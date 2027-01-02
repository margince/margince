// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import (
	"fmt"
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/closerisk"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// Subject is one deal as a rule sees it, already assembled by the seam.
//
// Deliberately not the deals module's own row: a rule is a question about a
// handful of fields, and taking the whole record would make every rule test
// need a deal writer to say anything about a close date.
type Subject struct {
	DealID string
	Owner  string
	// What the record claims. AmountMinor nil is an unpriced deal — real
	// pipeline with no number to check.
	AmountMinor *int64
	Currency    string
	// The close date the deal carries, and whether anybody confirmed it.
	ExpectedClose    *time.Time
	CloseProvisional bool
	// Zone is the installation's reporting zone, which names the day a close
	// date is held against. Nil reads asOf's own location.
	Zone *time.Location
	// WinProbability is the deal's effective probability, and Likely whether
	// it reaches the installation's Likely threshold.
	WinProbability int
	Likely         bool
	StageName      string
	// StageID is the deal's stage, and StageEnteredAt when it last entered it,
	// or its creation when it never moved.
	StageID        string
	StageEnteredAt time.Time
	// The net total of the most recent sent or accepted offer, when there is one.
	// A deal's value has no tax, so the offer is compared without it.
	OfferNetMinor *int64
	// The total of the signed contract, when there is one.
	ContractTotalMinor *int64
	// How many times the close date has been pushed within this period.
	CloseDatePushes int
	// Whether anybody wrote a next step — an open task or a booked upcoming
	// meeting on the deal. Existence only, deliberately: the step's own text is
	// activity content with an audience of its own, and no rule needs the words
	// to ask whether there are any.
	HasNextStep bool
	// Whether an economic buyer has been identified on the deal.
	HasEconomicBuyer bool
	// How many of the deal's stage's REQUIRED exit criteria no unrefuted
	// evidence says are met. Zero for a stage that declares none. The scan's
	// reader sets it; other readers leave it at zero.
	UnmetExitCriteria int
	// How many of them it says are met.
	MetExitCriteria int
	// Viability is the deals module's assessment of whether the customer still
	// supports the deal. Nil where nobody assessed it, which raises nothing.
	Viability *SubjectViability
	// Undecided says why no rule will settle the deal. The scan's reader always
	// sets it; a zero Reason raises nothing.
	Undecided *Undecided
}

// SubjectViability is one deal's viability assessment as the scan stores it.
type SubjectViability struct {
	Outcome    viability.Outcome
	Reasons    []viability.Reason
	SilentDays int
	// Fingerprint is what the assessment read. The freshness check compares it
	// with the deal's current one to find the deals worth checking again.
	Fingerprint string
	// AnsweredUntil is when a colleague's earlier answer stops holding.
	AnsweredUntil *time.Time
}

// Finding is what a rule noticed, before it becomes a stored exception.
//
// Claim and Observed hold STRUCTURED values only — a date, a minor-unit amount,
// an id. Never a snippet lifted from an activity body: a frozen copy of a
// protected sentence outlives the protection on its source, which is how
// narrowing after birth stops being privacy.
type Finding struct {
	SubjectKind string
	Type        string
	SubjectID   string
	Claim       map[string]any
	Observed    map[string]any
	Severity    string
	// How much money the finding puts in question. Nil where it cannot be said
	// — different from zero, which would claim nothing is at stake.
	AffectedMinor *int64
	Currency      string
	// OtherID is the second deal of a finding about a pair of deals, empty for
	// every other. SubjectID stays the one deal the finding is filed on.
	OtherID string
	// ProgressAt is the newest customer progress, never stored. An answered
	// decision reopens when it is newer than the answer.
	ProgressAt *time.Time
}

// The exception types, and the one place they are named.
const (
	TypeClosePast        = "close_past"
	TypeCloseUnconfirmed = "close_unconfirmed"
	TypeClosePushed      = "close_pushed"
	TypeAmountVsOffer    = "amount_vs_offer"
	TypeAmountVsContract = "amount_vs_contract"
	TypeNoNextStep       = "no_next_step"
	TypeNoEconomicBuyer  = "no_economic_buyer"
	TypeCommitUnpriced   = "commit_unpriced"
	TypeStageExitUnmet   = "stage_exit_unmet"
	// TypeDuplicateMotion is a pair finding: two open deals of one account that
	// read as one buying motion. It is asked of a PairSubject, not of a Subject,
	// so it is not in Rules().
	TypeDuplicateMotion = "duplicate_motion"
	// TypeDealUndecided is an open deal no rule will settle, so its owner decides.
	TypeDealUndecided = "deal_undecided"
)

// DuplicateMotionWindowDays is how far apart two deals' close dates may lie and
// still be one buying motion.
const DuplicateMotionWindowDays = 60

// TypeBuyerSilent is a RETIRED type. Stored findings keep it for their
// history. A pass that read the mailbox clears the open ones, because no rule
// raises them any more.
const TypeBuyerSilent = "buyer_silent"

// TypeDealViability is a RETIRED type: Margince closes a deal the customer
// stopped answering itself, so nobody is asked to review one. Stored findings
// keep it for their history.
const TypeDealViability = "deal_viability"

// retiredRules are types no rule raises, with the sources a pass must have read
// before it may close their open findings in absence.
var retiredRules = []Rule{{Type: TypeBuyerSilent, Needs: []string{sourceMail}}}

// sourceMail names the mailbox among the coverage sources.
const sourceMail = "mail"

// DealAmountTypes are the types whose claim and observed slots carry money that
// discloses the deal's amount. That money is the amount itself, or the offer or
// contract total it differs from by the masked gap. A reader under a mask on
// deal.amount_minor is shown neither slot. Held by
// TestEveryRuleQuotingMoneyIsADealAmountType.
func DealAmountTypes() []string {
	return []string{TypeAmountVsOffer, TypeAmountVsContract}
}

// slotWinProbability is the claim key naming the probability a finding is
// about.
const slotWinProbability = "win_probability"

// Severities, ordered by how much a reader should drop to look.
const (
	SeverityLow    = "low"
	SeverityMedium = "medium"
	SeverityHigh   = "high"
)

// Rule is one question asked of one deal.
//
// Pure: no clock of its own, no database. `asOf` arrives as the day the run is
// for, so a rule's answer is a function of its inputs and a test can state the
// day it means rather than depending on when it ran.
type Rule struct {
	// Type is the exception type this rule mints, and the two are one-to-one:
	// a rule that could mint two types would give one finding two identities
	// and a reader two things to resolve.
	Type string
	// Needs names the coverage sources this rule stands on, both to raise a
	// finding and to clear one. A rule that reads only the deal graph needs
	// none: the subjects read itself proves the graph was reachable.
	Needs []string
	// AnsweredBy is the viability reason behind this rule's question. The walk
	// skips the rule where viability judged the deal without that reason, and
	// on a judged deal its finding files no task (ViabilityAnsweredTypes).
	AnsweredBy viability.Reason
	Ask        func(asOf time.Time, s Subject, cfg Config) *Finding
}

// ViabilityAnsweredTypes are the rule types the viability decision answers.
// It asks nobody about a deal it judged, so their findings file no task there.
func ViabilityAnsweredTypes() []string {
	var out []string
	for _, rule := range Rules() {
		if rule.AnsweredBy != "" {
			out = append(out, rule.Type)
		}
	}
	return out
}

// answeredOtherwise reports a rule whose question the viability decision
// answered "no" on this deal. A deal it could not judge keeps the record's own
// answer. The bundler's twin is bundleableFindings in compose/assurancebundle.go.
func answeredOtherwise(rule Rule, s Subject) bool {
	return rule.AnsweredBy != "" && judged(s) && !slices.Contains(s.Viability.Reasons, rule.AnsweredBy)
}

// judged reports a deal the viability decision could judge.
func judged(s Subject) bool {
	return s.Viability != nil && s.Viability.Outcome != viability.OutcomeUnknown
}

// lacksNextStep is the one answer to "does the deal lack a next step": the
// viability decision's where it judged the deal, else the record's. A wait the
// customer asked for, or a meeting they accepted, is a next step.
func lacksNextStep(s Subject) bool {
	if judged(s) {
		return slices.Contains(s.Viability.Reasons, viability.ReasonNoNextStep)
	}
	return !s.HasNextStep
}

// Config is what an installation decides rather than the product.
type Config struct {
	// MaterialMinor is the amount below which a discrepancy is not worth a
	// contact's morning.
	MaterialMinor int64
	// MaxClosePushes is how many times a date may move before the date itself
	// is the finding rather than the moves.
	MaxClosePushes int
}

// DefaultConfig is what an installation gets before it decides otherwise.
func DefaultConfig() Config {
	return Config{MaterialMinor: 100_000, MaxClosePushes: 2}
}

// Rules are the questions the nightly pass asks, in a fixed order.
//
// A slice rather than a map: the order is what a reader sees, and a map would
// reorder the findings between runs for no reason anybody chose.
//
// Held by: TestEveryAssuranceRuleAdmitsAndRefuses (gates/assurancerules_test.go),
// which derives the rule types from this file's own constants and fails when
// one is declared that no test exercises.
func Rules() []Rule {
	return []Rule{
		closePast(), closeUnconfirmed(), closePushed(),
		amountVsOffer(), amountVsContract(),
		noNextStep(), noEconomicBuyer(), commitUnpriced(),
		stageExitUnmet(), dealUndecided(),
	}
}

// A committed deal whose close date has already gone by. The commonest finding
// there is, and the one that quietly inflates a quarter: nobody moved the date,
// so the deal still counts toward a period it cannot close in.
func closePast() Rule {
	return Rule{Type: TypeClosePast, AnsweredBy: viability.ReasonCloseDateUnsupported, Ask: func(asOf time.Time, s Subject, _ Config) *Finding {
		zone := s.Zone
		if zone == nil {
			zone = asOf.Location()
		}
		if s.ExpectedClose == nil || !closerisk.Overdue(*s.ExpectedClose, asOf, zone) {
			return nil
		}
		return &Finding{
			Type: TypeClosePast, SubjectID: s.DealID, Severity: SeverityHigh,
			Claim:         map[string]any{"expected_close": s.ExpectedClose.Format(time.DateOnly)},
			Observed:      map[string]any{"as_of": storekit.WorkspaceDay(asOf, zone).Format(time.DateOnly)},
			AffectedMinor: s.AmountMinor, Currency: s.Currency,
		}
	}}
}

// A Likely deal whose date nobody confirmed. It is in the forecast on a
// guess, which the evidence reading excludes. A manager asking "are we sure"
// is asking about such a deal.
func closeUnconfirmed() Rule {
	return Rule{Type: TypeCloseUnconfirmed, AnsweredBy: viability.ReasonCloseDateUnsupported, Ask: func(_ time.Time, s Subject, _ Config) *Finding {
		if !s.Likely || !s.CloseProvisional {
			return nil
		}
		return &Finding{
			Type: TypeCloseUnconfirmed, SubjectID: s.DealID, Severity: SeverityMedium,
			Claim:         map[string]any{slotWinProbability: s.WinProbability},
			Observed:      map[string]any{"close_provisional": true},
			AffectedMinor: s.AmountMinor, Currency: s.Currency,
		}
	}}
}

// A date that keeps moving. Each individual move is defensible; the pattern is
// the finding, and it is invisible to anyone looking at the deal today.
func closePushed() Rule {
	return Rule{Type: TypeClosePushed, Ask: func(_ time.Time, s Subject, cfg Config) *Finding {
		if !closeKeepsMoving(s, cfg) {
			return nil
		}
		return &Finding{
			Type: TypeClosePushed, SubjectID: s.DealID, Severity: SeverityMedium,
			Claim:         map[string]any{"max_pushes": cfg.MaxClosePushes},
			Observed:      map[string]any{"pushes": s.CloseDatePushes},
			AffectedMinor: s.AmountMinor, Currency: s.Currency,
		}
	}}
}

// The deal says one number and the offer that was sent says another. Both are
// without tax: the deal's value never carries it, and the offer's net is the
// figure that compares. The buyer is looking at the offer.
func amountVsOffer() Rule {
	return Rule{Type: TypeAmountVsOffer, Needs: []string{"offers"}, Ask: func(_ time.Time, s Subject, cfg Config) *Finding {
		return amountDisagreement(TypeAmountVsOffer, s, s.OfferNetMinor, "offer_net", cfg)
	}}
}

// The deal says one number and the signed contract says another. Worse than
// the offer case: this one has a signature on it.
// No Needs: the contract table is native to the run's own database, so the
// subjects read succeeding is what proves it was reachable — there is no
// graded coverage source for it to stand on.
func amountVsContract() Rule {
	return Rule{Type: TypeAmountVsContract, Ask: func(_ time.Time, s Subject, cfg Config) *Finding {
		f := amountDisagreement(TypeAmountVsContract, s, s.ContractTotalMinor, "contract_total", cfg)
		if f != nil {
			f.Severity = SeverityHigh
		}
		return f
	}}
}

// amountDisagreement is the shared shape of the two money rules.
//
// Below the materiality threshold it says nothing: a discrepancy of a few cents
// is rounding somewhere, and a finding about it costs a contact's morning to
// dismiss.
func amountDisagreement(kind string, s Subject, against *int64, slot string, cfg Config) *Finding {
	if s.AmountMinor == nil || against == nil {
		return nil
	}
	gap := *s.AmountMinor - *against
	if gap < 0 {
		gap = -gap
	}
	if gap < cfg.MaterialMinor {
		return nil
	}
	return &Finding{
		Type: kind, SubjectID: s.DealID, Severity: SeverityMedium,
		Claim:         map[string]any{"amount_minor": *s.AmountMinor},
		Observed:      map[string]any{slot: *against},
		AffectedMinor: &gap, Currency: s.Currency,
	}
}

// A Likely deal with nobody's next move written down. Not a
// bookkeeping complaint: a deal nobody can say the next step for is usually a
// deal that has stopped moving.
func noNextStep() Rule {
	return Rule{Type: TypeNoNextStep, AnsweredBy: viability.ReasonNoNextStep, Ask: func(_ time.Time, s Subject, _ Config) *Finding {
		if !s.Likely || !lacksNextStep(s) {
			return nil
		}
		return &Finding{
			Type: TypeNoNextStep, SubjectID: s.DealID, Severity: SeverityLow,
			Claim:         map[string]any{slotWinProbability: s.WinProbability},
			Observed:      map[string]any{"has_next_step": false},
			AffectedMinor: s.AmountMinor, Currency: s.Currency,
		}
	}}
}

// A Likely deal with nobody identified who can sign. Late-stage deals
// without an economic buyer are where forecasts go to die.
func noEconomicBuyer() Rule {
	return Rule{Type: TypeNoEconomicBuyer, Ask: func(_ time.Time, s Subject, _ Config) *Finding {
		if !s.Likely || s.HasEconomicBuyer {
			return nil
		}
		return &Finding{
			Type: TypeNoEconomicBuyer, SubjectID: s.DealID, Severity: SeverityHigh,
			Claim:         map[string]any{slotWinProbability: s.WinProbability},
			Observed:      map[string]any{"economic_buyer": false},
			AffectedMinor: s.AmountMinor, Currency: s.Currency,
		}
	}}
}

// A Likely deal with no price on it. It is counted as eligible pipeline and
// contributes nothing to the money, which is correct. A deal rated that
// high that nobody has priced is worth asking about.
func commitUnpriced() Rule {
	return Rule{Type: TypeCommitUnpriced, Ask: func(_ time.Time, s Subject, _ Config) *Finding {
		if !s.Likely || s.AmountMinor != nil {
			return nil
		}
		return &Finding{
			Type: TypeCommitUnpriced, SubjectID: s.DealID, Severity: SeverityMedium,
			Claim:    map[string]any{slotWinProbability: s.WinProbability},
			Observed: map[string]any{"amount_minor": nil},
		}
	}}
}

// LogicalKey is an exception's stable identity: the type and the record it is
// about, never the value observed.
//
// Keyed on the value, a close date that moved twice would be three exceptions
// and somebody would resolve the same finding three times.
func LogicalKey(f Finding) string {
	// A pair names both deals in id order, one identity whichever it is filed on.
	if f.OtherID != "" {
		return fmt.Sprintf("%s:%s:%s", f.Type, min(f.SubjectID, f.OtherID), max(f.SubjectID, f.OtherID))
	}
	return fmt.Sprintf("%s:%s", f.Type, f.SubjectID)
}

// closeDayOn places a close date, a zoneless day, on loc's calendar, so it
// compares with a day cut in loc.
func closeDayOn(closeDate *time.Time, loc *time.Location) time.Time {
	return time.Date(closeDate.Year(), closeDate.Month(), closeDate.Day(), 0, 0, 0, 0, loc)
}

// A deal in a stage whose own exit criteria are only partly met, or a Likely
// one that misses any. A deal that has met none and is not Likely is at the
// start of its stage, where there is nothing to ask yet.
//
// Met means unrefuted evidence saying so. A criterion whose evidence was
// contradicted later is unmet again, which is why the evidence carries a
// refutation rather than being deleted.
func stageExitUnmet() Rule {
	return Rule{Type: TypeStageExitUnmet, Ask: func(_ time.Time, s Subject, _ Config) *Finding {
		if s.UnmetExitCriteria == 0 || (!s.Likely && s.MetExitCriteria == 0) {
			return nil
		}
		return &Finding{
			Type: TypeStageExitUnmet, SubjectID: s.DealID, Severity: SeverityMedium,
			Claim:         map[string]any{"stage": s.StageName},
			Observed:      map[string]any{"unmet_exit_criteria": s.UnmetExitCriteria},
			AffectedMinor: s.AmountMinor, Currency: s.Currency,
		}
	}}
}
