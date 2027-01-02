// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The rule that closes a silent or refused deal, and the reason it names when
// it does not.

import (
	"slices"
	"time"

	"github.com/margince/margince/backend/internal/modules/assurance"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/viability"
)

// closeReason is what the close rule decided, as the deal card names it.
type closeReason string

const (
	closeDue             closeReason = "would_close"
	closeNoOwner         closeReason = "no_owner"
	closeLegalHold       closeReason = "legal_hold"
	closeUpdatesPaused   closeReason = "updates_paused"
	closeSwitchedOff     closeReason = "switched_off"
	closeNoLostStage     closeReason = "no_lost_stage"
	closeMailUnread      closeReason = "mail_not_read"
	closeCustomerWaiting closeReason = "customer_waiting"
	closeMeetingAhead    closeReason = "meeting_ahead"
	closeReplyOwed       closeReason = "reply_owed"
	closeUnanswered      closeReason = "unanswered_request"
	closeAnsweredEarlier closeReason = "answered_earlier"
	closeContactSinceNo  closeReason = "contact_since_no"
	closeMailStillFiling closeReason = "mail_still_filing"
	closeSilenceTooShort closeReason = "silence_too_short"
	// closeOwnerCannotEdit is only said on the card: the write asks it itself.
	closeOwnerCannotEdit closeReason = "owner_cannot_edit"
)

// closeStanding is the reason, with the next date the answer can change on.
// on is nil when the clock alone changes nothing.
type closeStanding struct {
	reason closeReason
	on     *time.Time
}

// closeRules is what the rule reads that is the same for every deal. While
// silenceHeld, the stakeholder mail backfill has not yet filed the mail that
// decides whether the customer was answering.
type closeRules struct {
	threshold   int
	now         time.Time
	zone        *time.Location
	silenceHeld bool
	paused      bool
	// autoOff is the installation's automatic changes turned off, not an owner's choice.
	autoOff bool
}

// decideClose is the rule. A deal closes when the customer refused, or after
// threshold days of silence, and nothing closeBlocker names is in the way. A
// refusal does not rest on silence, so the backfill does not hold it.
func decideClose(subject assurance.Subject, facts closeFacts, rules closeRules) (closeDecision, closeStanding) {
	owner, ownerErr := ids.Parse(subject.Owner)
	deal, dealErr := ids.Parse(subject.DealID)
	if ownerErr != nil || dealErr != nil {
		return closeDecision{}, closeStanding{reason: closeNoOwner}
	}
	assessed := subject.Viability
	if blocked := closeBlocker(assessed, facts, rules); blocked.reason != "" {
		return closeDecision{}, blocked
	}
	decision := closeDecision{deal: ids.From[ids.DealKind](deal), owner: owner}
	silentDays, keptDays, hidesDate := facts.silences(assessed, rules)
	switch {
	case slices.Contains(assessed.Reasons, viability.ReasonCustomerDeclined) && facts.refusalStands():
		decision.code, decision.reason = deals.LossReasonOther, systemtext.Literal("deal.customer_declined")
		decision.reasonCode, decision.refusal = "deal.customer_declined", facts.refusal
		return decision, closeStanding{reason: closeDue}
	// Silence never closes on a question of theirs; a refusal above still does.
	case facts.unanswered:
		return closeDecision{}, facts.requestStanding(closeUnanswered)
	case !rules.silenceHeld && silentReason(assessed.Reasons) && silentDays > rules.threshold && keptDays > rules.threshold:
		decision.code = deals.LossReasonWentSilent
		decision.reason = silenceReason(silentDays, hidesDate, rules.threshold)
		decision.reasonCode, decision.reasonDays = silenceReasonParts(silentDays, hidesDate, rules.threshold)
		return decision, closeStanding{reason: closeDue}
	}
	quiet := quietSpell{days: min(silentDays, keptDays), hidden: hidesDate || keptDays < silentDays}
	return closeDecision{}, stillOpen(assessed, rules, quiet)
}

// silences counts the quiet days of the customer and of the colleagues.
// hidesDate says a message not every member may read set the customer's.
func (f closeFacts) silences(assessed *assurance.SubjectViability, rules closeRules) (silentDays, keptDays int, hidesDate bool) {
	silentDays = min(assessed.SilentDays, daysSince(f.anyProgressAt, f.anyProgressDateOnly, rules.now, rules.zone))
	keptDays = daysSince(f.keptOpenAt(), false, rules.now, rules.zone) // a logged row's created_at, an instant
	return silentDays, keptDays, silentDays < assessed.SilentDays || after(f.anyProgressAt, f.sharedProgressAt)
}

// refusalStands reports a refusal no later contact or work answered.
func (f closeFacts) refusalStands() bool {
	return after(f.refusalAt, f.keptOpenAt()) && after(f.refusalAt, f.anyProgressAt)
}

// closeBlocker names what stops any close, or nothing. The first one wins.
func closeBlocker(assessed *assurance.SubjectViability, facts closeFacts, rules closeRules) closeStanding {
	switch {
	case facts.ownerGone:
		return closeStanding{reason: closeNoOwner}
	case facts.legalHold:
		return closeStanding{reason: closeLegalHold}
	case rules.paused:
		return closeStanding{reason: closeUpdatesPaused}
	case !facts.switchedOn:
		return closeStanding{reason: closeSwitchedOff}
	case facts.noLostStage:
		return closeStanding{reason: closeNoLostStage}
	case !facts.mailRead || assessed == nil || slices.Contains(assessed.Reasons, viability.ReasonCoverageUnknown):
		return closeStanding{reason: closeMailUnread}
	case facts.waitUntil != nil && rules.now.Before(*facts.waitUntil):
		return closeStanding{reason: closeCustomerWaiting, on: facts.waitUntil}
	case facts.meetingAhead:
		return closeStanding{reason: closeMeetingAhead, on: facts.meetingAt}
	case facts.replyOwed:
		return facts.requestStanding(closeReplyOwed)
	}
	return closeStanding{}
}

// requestStanding names why a request holds the deal. One not every member may
// read is not named: the card then says only that the silence is too short.
func (f closeFacts) requestStanding(named closeReason) closeStanding {
	if f.requestPrivate {
		return closeStanding{reason: closeSilenceTooShort}
	}
	return closeStanding{reason: named}
}

// quietSpell is how long both the customer and the colleagues have been silent.
// hidden says an activity not every member may read can have set it, so no
// date may be counted from it.
type quietSpell struct {
	days   int
	hidden bool
}

// stillOpen says why a deal nothing blocks is not due.
func stillOpen(assessed *assurance.SubjectViability, rules closeRules, quiet quietSpell) closeStanding {
	silent := silentReason(assessed.Reasons)
	switch {
	case slices.Contains(assessed.Reasons, viability.ReasonCustomerDeclined):
		return closeStanding{reason: closeContactSinceNo}
	case !silent && after(assessed.AnsweredUntil, &rules.now):
		return closeStanding{reason: closeAnsweredEarlier, on: assessed.AnsweredUntil}
	}
	if wait := rules.threshold + 1 - quiet.days; wait > 0 {
		if quiet.hidden {
			return closeStanding{reason: closeSilenceTooShort}
		}
		y, m, d := rules.now.In(rules.zone).Date()
		on := time.Date(y, m, d+wait, 12, 0, 0, 0, rules.zone)
		return closeStanding{reason: closeSilenceTooShort, on: &on}
	}
	if rules.silenceHeld && silent {
		return closeStanding{reason: closeMailStillFiling}
	}
	return closeStanding{reason: closeSilenceTooShort}
}

func silentReason(reasons []viability.Reason) bool {
	return slices.Contains(reasons, viability.ReasonCustomerSilent) ||
		slices.Contains(reasons, viability.ReasonNeverContacted)
}

// after reports whether at is later than since; a missing since is always
// earlier, and a missing at is never later.
func after(at, since *time.Time) bool {
	return at != nil && (since == nil || at.After(*since))
}

// daysSince counts days from at to now; a missing at is longer ago than any
// threshold.
func daysSince(at *time.Time, dateOnly bool, now time.Time, zone *time.Location) int {
	if at == nil {
		return int(^uint(0) >> 1)
	}
	return occurredday.DaysSince(occurredday.Moment{At: *at, DateOnly: dateOnly}, now, zone)
}
