// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The deals block of the morning email. It reads Home's own answer, so the
// buyer, the sentence, the date and the link are the ones the Home row shows.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/briefs"
	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/emailview"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/deadline"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// morningDealLines is how many obligation deals the email names; the rest are
// counted and wait on Home.
const morningDealLines = 5

// morningTask is the item source of a task the email holds at its send.
const morningTask = "task"

// morningHomeDeal is the item source of a deal line. The item carries the
// fingerprint of its advice and the basis holds the deal at its standing.
const morningHomeDeal = "home_deal"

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
		if !row.CountsForToday || !ownsDeal(row) {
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

// ownsDeal says the reader owns the deal. The personal email answers the
// deals the reader answers. A deal that only sits on an account the reader
// owns belongs to its owner's email and stays on Home.
func ownsDeal(row crmcontracts.HomeDealRow) bool {
	return row.ReaderRole == crmcontracts.HomeDealRowReaderRoleDealOwner || row.ReaderRole == crmcontracts.HomeDealRowReaderRoleBoth
}

// homeDealItem is one deal as a line of the email. It holds the deal, the
// buyer, the sentence Home shows and the due time. It also holds a mark when
// the last email carried the same advice. The sentence is Home's own text.
func homeDealItem(row crmcontracts.HomeDealRow, last *briefs.SubmittedMail, words mailcopy.Copy, zone *time.Location) emailview.Item {
	item := emailview.Item{Title: mailcopy.OneLine(row.Name), Verb: words.MailReview}
	if buyer := homeBuyerName(row); buyer != "" {
		item.Lines = append(item.Lines, emailview.Line{Text: words.MorningBuyer + ": " + mailcopy.OneLine(buyer)})
	}
	item.Lines = append(item.Lines, emailview.Line{Text: mailcopy.OneLine(row.Sentence.Text)})
	if row.Due != nil {
		item.Lines = append(item.Lines, emailview.Line{Text: words.MailDue + ": " + homeDueText(*row.Due, words, zone), Tone: emailview.Info})
	}
	if homeAdviceUnchanged(row, last) {
		item.Lines = append(item.Lines, emailview.Line{Text: words.MorningUnchanged})
	}
	return item
}

// homeBuyerName is the contact the row's action is about, else the contact its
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

// homeAdviceFingerprint names the decision a deal line carries: its state, its
// sentence, its source, its due time and its action. The sentence changes with
// the clock, so a deal whose day came round is a new decision.
func homeAdviceFingerprint(row crmcontracts.HomeDealRow) string {
	parts := []string{string(row.State), row.Sentence.Text, string(row.Source.Kind)}
	if row.Source.Ref != nil {
		parts = append(parts, row.Source.Ref.Id.String())
	}
	if row.Source.At != nil {
		parts = append(parts, row.Source.At.UTC().Format(time.RFC3339Nano))
	}
	if row.Due != nil {
		parts = append(parts, row.Due.At.UTC().Format(time.RFC3339Nano), fmt.Sprint(row.Due.HasTime), string(row.Due.Owner))
	}
	if row.Action != nil {
		parts = append(parts, string(row.Action.Kind), fmt.Sprint(row.Action.TaskId))
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(sum[:8])
}

// homeAdviceUnchanged says the last email the relay accepted carried this very
// decision for the deal.
func homeAdviceUnchanged(row crmcontracts.HomeDealRow, last *briefs.SubmittedMail) bool {
	return last != nil && last.Decisions[row.Id.String()] == homeAdviceFingerprint(row)
}

// appendHomeObligations adds the deals that owe the reader a move today.
func (s *morningSelection) appendHomeObligations(rows []crmcontracts.HomeDealRow, base string, words mailcopy.Copy) {
	named := 0
	for _, row := range rows {
		if s.leaves(row) {
			continue
		}
		if named == 0 {
			s.body.Heading(words.MorningDeals)
		}
		s.appendHomeDeal(row, base, words)
		named++
	}
}

// appendHomeSuggestion adds the one call Margince suggests, apart from the
// obligations.
func (s *morningSelection) appendHomeSuggestion(row *crmcontracts.HomeDealRow, base string, words mailcopy.Copy) {
	if row == nil || s.leaves(*row) {
		return
	}
	s.body.Heading(words.MorningSuggested)
	s.appendHomeDeal(*row, base, words)
}

// leaves says the send basis excluded the deal, or the task its action rests on.
func (s *morningSelection) leaves(row crmcontracts.HomeDealRow) bool {
	return s.excluded[ids.UUID(row.Id)] || row.Action != nil && row.Action.TaskId != nil && s.excluded[ids.UUID(*row.Action.TaskId)]
}

func (s *morningSelection) appendHomeDeal(row crmcontracts.HomeDealRow, base string, words mailcopy.Copy) {
	s.body.Item(homeDealItem(row, s.last, words, s.zone))
	s.body.ItemAction(words.MailReview, mailcopy.Destination(base, mailcopy.HomeDealFragment(row.Id.String())))
	s.included = append(s.included, morningItem{source: morningHomeDeal, id: row.Id.String(), fingerprint: homeAdviceFingerprint(row)})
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
		if row.Due == nil || row.Due.Owner != crmcontracts.HomeDealDueOwnerMargince {
			continue
		}
		at := row.Due.At
		if deadline.Passed(&at, now) || at.Equal(now) {
			continue
		}
		if next == nil || at.Before(*next) {
			next = &at
		}
	}
	return next
}

// morningDecisions is the advice fingerprint of each deal the body names.
func morningDecisions(items []morningItem) map[string]string {
	out := map[string]string{}
	for _, item := range items {
		if item.source == morningHomeDeal {
			out[item.id] = item.fingerprint
		}
	}
	return out
}
