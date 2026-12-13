// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deals block of the morning email. It reads Home's own answer, so the
// buyer, the sentence, the date and the link are the ones the Home row shows.

import (
	"fmt"
	"time"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// morningDealLines is how many obligation deals the email names; the rest are
// counted and wait on Home.
const morningDealLines = 5

// morningTask is the item source of a task the email holds at its send.
const morningTask = "task"

// homeMailPlan sorts Home's deal rows into what the email names.
type homeMailPlan struct {
	obligations []crmcontracts.HomeDealRow
	suggestion  *crmcontracts.HomeDealRow
	// rest is how many counted deals the email does not name.
	rest int
}

// planHomeMail picks the deals in Act now and Review, in Home's order, and the
// top Suggested deal. A deal with no permitted channel does not count for the
// day and is left out, as Home leaves it out of its counts.
func planHomeMail(rows []crmcontracts.HomeDealRow) homeMailPlan {
	var plan homeMailPlan
	var suggested []crmcontracts.HomeDealRow
	for _, row := range rows {
		if !row.CountsForToday {
			continue
		}
		switch row.State {
		case crmcontracts.HomeDealRowStateActNow, crmcontracts.HomeDealRowStateReview:
			plan.obligations = append(plan.obligations, row)
		case crmcontracts.HomeDealRowStateSuggested:
			suggested = append(suggested, row)
		}
	}
	if len(suggested) > 0 {
		plan.suggestion = &suggested[0]
		plan.rest += len(suggested) - 1
	}
	if over := len(plan.obligations) - morningDealLines; over > 0 {
		plan.rest += over
		plan.obligations = plan.obligations[:morningDealLines]
	}
	return plan
}

// homeDealItem is one deal as a line of the email: the deal, the buyer, the
// sentence Home shows, the due time and a mark when the advice is the one the
// last email carried. The sentence is Home's text and never a second wording.
func homeDealItem(row crmcontracts.HomeDealRow, previous *time.Time, words mailcopy.Copy, zone *time.Location) emailview.Item {
	item := emailview.Item{Title: mailcopy.OneLine(row.Name), Verb: words.MailReview}
	if buyer := homeBuyerName(row); buyer != "" {
		item.Lines = append(item.Lines, emailview.Line{Text: words.MorningBuyer + ": " + mailcopy.OneLine(buyer)})
	}
	item.Lines = append(item.Lines, emailview.Line{Text: mailcopy.OneLine(row.Sentence.Text)})
	if row.Due != nil {
		item.Lines = append(item.Lines, emailview.Line{Text: words.MailDue + ": " + homeDueText(*row.Due, words, zone), Tone: emailview.Info})
	}
	if homeAdviceUnchanged(row, previous) {
		item.Lines = append(item.Lines, emailview.Line{Text: words.MorningUnchanged})
	}
	return item
}

// homeBuyerName is the contact the row's action is about, else the person its
// source names.
func homeBuyerName(row crmcontracts.HomeDealRow) string {
	if row.Contact != nil && row.Contact.Name != "" {
		return row.Contact.Name
	}
	if row.Source.Party != nil {
		return row.Source.Party.Name
	}
	return ""
}

// homeDueText names the due day, with the clock only when the due time has one.
func homeDueText(due crmcontracts.HomeDealDue, words mailcopy.Copy, zone *time.Location) string {
	at := due.At
	if zone != nil {
		at = at.In(zone)
	}
	if due.HasTime {
		return words.Instant(at)
	}
	return words.Date(at)
}

// homeAdviceUnchanged says the sentence was made before the last morning mail
// went out. Home makes a new sentence when the standing changes, so an older
// one is the advice the reader has already had.
func homeAdviceUnchanged(row crmcontracts.HomeDealRow, previous *time.Time) bool {
	return previous != nil && !row.Sentence.MadeAt.After(*previous)
}

// appendHomeObligations adds the deals that owe the reader a move today.
func (s *morningSelection) appendHomeObligations(rows []crmcontracts.HomeDealRow, previous *time.Time, base string, words mailcopy.Copy) {
	named := 0
	for _, row := range rows {
		if s.holdsTask(row) {
			continue
		}
		if named == 0 {
			s.body.Heading(words.MorningDeals)
		}
		s.appendHomeDeal(row, previous, base, words)
		named++
	}
}

// appendHomeSuggestion adds the one call Margince suggests, apart from the
// obligations.
func (s *morningSelection) appendHomeSuggestion(row *crmcontracts.HomeDealRow, previous *time.Time, base string, words mailcopy.Copy) {
	if row == nil || s.holdsTask(*row) {
		return
	}
	s.body.Heading(words.MorningSuggested)
	s.appendHomeDeal(*row, previous, base, words)
}

// holdsTask says the deal's action rests on a task the send basis excluded.
func (s *morningSelection) holdsTask(row crmcontracts.HomeDealRow) bool {
	return row.Action != nil && row.Action.TaskId != nil && s.excluded[ids.UUID(*row.Action.TaskId)]
}

func (s *morningSelection) appendHomeDeal(row crmcontracts.HomeDealRow, previous *time.Time, base string, words mailcopy.Copy) {
	s.body.Item(homeDealItem(row, previous, words, s.zone))
	s.body.ItemAction(words.MailReview, mailcopy.Destination(base, mailcopy.HomeDealFragment(row.Id.String())))
	if row.Action != nil && row.Action.TaskId != nil {
		s.included = append(s.included, morningItem{source: morningTask, id: row.Action.TaskId.String()})
	}
	s.shown++
}

// appendHomeRest counts the deals the email does not name.
func (s *morningSelection) appendHomeRest(rest int, words mailcopy.Copy) {
	if rest > 0 {
		s.body.Paragraph(fmt.Sprintf(words.MorningMoreDeals, rest))
	}
}

// nextPlannedReview is the soonest day Margince set to check a waiting or
// scheduled deal again, after now.
func nextPlannedReview(rows []crmcontracts.HomeDealRow, now time.Time) *time.Time {
	var next *time.Time
	for _, row := range rows {
		if row.Due == nil || row.Due.Owner != crmcontracts.HomeDealDueOwnerMargince || !row.Due.At.After(now) {
			continue
		}
		if next == nil || row.Due.At.Before(*next) {
			at := row.Due.At
			next = &at
		}
	}
	return next
}
