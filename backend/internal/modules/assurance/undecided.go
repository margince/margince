// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package assurance

import "time"

// UndecidedReason is why no rule will settle an open deal. A deal carries one.
type UndecidedReason string

// The reasons, in the order they are asked.
const (
	UndecidedUnansweredRequest  UndecidedReason = "unanswered_request"
	UndecidedRefusedThenContact UndecidedReason = "refused_then_contact"
	UndecidedColdOutreach       UndecidedReason = "cold_outreach"
	UndecidedExpiredOffer       UndecidedReason = "expired_offer"
	UndecidedSilentCloseOff     UndecidedReason = "silent_close_off"
)

// The observed slots of a decision. The reason can change on one finding, so it
// is observed and never part of the key.
const (
	slotReason = "reason"
	slotDays   = "days"
)

// Undecided is the composition layer's judgement of one open deal. It needs the
// automatic close's own rule, which this module cannot read.
type Undecided struct {
	Reason UndecidedReason
	// Days is the quiet or expired stretch the reason rests on, zero for none.
	Days int
	// WeightedMinor is what the forecast counts for the deal, in Currency, the
	// base currency. Nil when no current forecast counts it.
	WeightedMinor *int64
	Currency      string
	// ProgressAt is the newest customer progress about this deal, of every audience.
	ProgressAt *time.Time
	// Held says the deal's mail was not read, so an open decision stays as is.
	Held bool
}

// dealUndecided asks the owner about a deal nothing else will settle.
func dealUndecided() Rule {
	return Rule{Type: TypeDealUndecided, Needs: []string{sourceMail}, Ask: func(_ time.Time, s Subject, _ Config) *Finding {
		u := s.Undecided
		if u == nil || u.Reason == "" {
			return nil
		}
		observed := map[string]any{slotReason: string(u.Reason)}
		if u.Days > 0 {
			observed[slotDays] = u.Days
		}
		return &Finding{
			Type: TypeDealUndecided, SubjectID: s.DealID, Severity: SeverityMedium,
			Claim: map[string]any{}, Observed: observed,
			AffectedMinor: u.WeightedMinor, Currency: u.Currency, ProgressAt: u.ProgressAt,
		}
	}}
}

// heldKey is the decision an unread deal keeps, empty for every other deal.
func heldKey(s Subject) string {
	if s.Undecided == nil || !s.Undecided.Held {
		return ""
	}
	return LogicalKey(Finding{Type: TypeDealUndecided, SubjectID: s.DealID})
}
