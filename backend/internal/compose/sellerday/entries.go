// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/dealstatus"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
)

const (
	// historyDepth is how far back a record is read, so the last message
	// received still shows under a run of our own later mail.
	historyDepth = 25
	newestShown  = 3
	newestNotes  = 2
	newestTasks  = 2
	recapDays    = 7

	// clockMinute is a time on the reader's clock. The review's own clock names
	// the zone once.
	clockMinute = "2006-01-02T15:04"

	entryReceived = "RECEIVED"
	entrySent     = "SENT"
	entryByHand   = "SENT BY HAND"
	entryNote     = "NOTE"
	entryDealRoom = "DEAL ROOM"
	entryTask     = "TASK"
)

// linkText is a web or mail link. The model cannot open one, and a tracking
// link can use up the room a message's words need.
var linkText = regexp.MustCompile(`<?(?:https?://|mailto:)[^\s>\]]+>?`)

// quoteMark is the mark a website form puts before each line of its visitor.
var quoteMark = regexp.MustCompile(`(?m)^> ?`)

// touchRole is how a fact reads one of its touches.
type touchRole int

const (
	touchText   touchRole = iota // the touch's own words, cut to touchRunes
	touchBuyer                   // a buyer's inbound words, kept as evidence
	touchListed                  // an open task, whose subject has a fact of its own
)

// roleIn lists an open task apart, because its subject has a fact of its own.
func roleIn(openTasks map[string]bool, a commonapi.Activity, role touchRole) touchRole {
	if openTasks[a.Id.String()] {
		return touchListed
	}
	return role
}

// entryLabel says what a touch is from recorded fields only, never from words
// in its text, so it holds in every language. RECEIVED claims no customer: a
// partner or a colleague can write in too, and the head names the writer.
func entryLabel(a commonapi.Activity) string {
	switch a.Kind {
	case commonapi.ActivityKindNote:
		switch optional.OrEmpty(a.SourceSystem) {
		case provenance.DealRoomSource:
			return entryDealRoom
		case provenance.WebFormSource:
			return entryReceived
		}
		return entryNote
	case commonapi.ActivityKindEmail, commonapi.ActivityKindMessage:
		switch activities.WriterSide(a) {
		case string(commonapi.ActivityDirectionInbound):
			return entryReceived
		case string(commonapi.ActivityDirectionOutbound):
			return sentLabel(deliveryOf(a))
		}
		return "SENDER SIDE UNKNOWN"
	case commonapi.ActivityKindCall, commonapi.ActivityKindMeeting:
		// The writer of a call is the seat that logged it, so only its side
		// says who called whom.
		if side := activities.WriterSide(a); side != "" {
			return strings.ToUpper(string(a.Kind) + ", " + side)
		}
	}
	return strings.ToUpper(string(a.Kind))
}

func deliveryOf(a commonapi.Activity) *commonapi.EmailDelivery {
	if a.EmailSummary != nil && a.EmailSummary.Delivery != nil {
		return a.EmailSummary.Delivery
	}
	return a.MessageDelivery
}

// A failed send cannot start a wait for a reply or fulfil a promise.
func sentLabel(delivery *commonapi.EmailDelivery) string {
	if delivery == nil || delivery.State == commonapi.EmailDeliveryStateSent {
		return entrySent
	}
	switch delivery.State {
	case commonapi.EmailDeliveryStateBounced:
		return "SENT, BOUNCED"
	case commonapi.EmailDeliveryStateParked:
		if optional.OrEmpty(delivery.ReasonCode) == deliveryreason.SentByHand {
			return entryByHand
		}
		return "NOT SENT, STOPPED"
	case commonapi.EmailDeliveryStatePending:
		return "NOT SENT YET"
	}
	return "DELIVERY UNKNOWN"
}

// exchangeOf keeps the newest exchanges, and the newest entry of each label
// when later ones would hide it. Notes and tasks have places of their own, so
// a run of them cannot push out a mail. Newest first.
func exchangeOf(history []commonapi.Activity) []commonapi.Activity {
	rows := slices.Clone(history)
	slices.SortStableFunc(rows, func(a, b commonapi.Activity) int { return b.OccurredAt.Compare(a.OccurredAt) })
	seen := map[string]int{}
	exchanges := 0
	return slices.DeleteFunc(rows, func(a commonapi.Activity) bool {
		label := entryLabel(a)
		seen[label]++
		switch label {
		case entryNote:
			return seen[label] > newestNotes
		case entryTask:
			// An open task can be a colleague's promise with no fact of its own.
			return seen[label] > newestTasks && (a.IsDone == nil || *a.IsDone)
		}
		exchanges++
		return exchanges > newestShown && seen[label] > 1
	})
}

// lastExchange states when a message last came in and went out, as dates the
// model need not work out from the entries. The read is bounded, so an older
// message can exist when none is seen.
func lastExchange(chosen []commonapi.Activity, loc *time.Location) string {
	last := func(labels ...string) string {
		for _, a := range chosen {
			if slices.Contains(labels, entryLabel(a)) {
				return entryTime(a, loc)
			}
		}
		return fmt.Sprintf("none in the last %d entries", historyDepth)
	}
	return "; last message received " + last(entryReceived) + ", sent " + last(entrySent, entryByHand)
}

// touchEntry reads a mail through its preview, which drops the quoted earlier
// mail and the signature that the stored body keeps. A buyer's inbound words are
// read from the body instead: a flattened preview cannot tell their quote from
// ours. An open task keeps only its body here.
func touchEntry(f *homereview.Fact, a commonapi.Activity, role touchRole, loc *time.Location) homereview.Entry {
	e := entryHead(a, loc)
	detail, subject := optional.OrEmpty(a.Body), optional.OrEmpty(a.Subject)
	if mail := a.EmailSummary; mail != nil {
		if mail.DisplayStatus == commonapi.EmailAccessStatusWithheld {
			e.Text = "withheld"
			return e
		}
		detail = readMail(f, &e, a, role, detail)
	}
	if role == touchListed {
		// The task's own fact states its subject and due date; only its body
		// is left to say here.
		subject = ""
	}
	detail = ownWords(a, detail)
	if role == touchBuyer && strings.TrimSpace(detail) != "" {
		f.BuyerEvidence = append(f.BuyerEvidence, dealstatus.Clip(detail, buyerRunes))
		e.Head += fmt.Sprintf(" [buyer_evidence %d]", len(f.BuyerEvidence))
		e.Text = subject
		return e
	}
	e.Text = entryText(detail, subject)
	if role == touchListed {
		e.Text = strings.TrimSpace(e.Text + " [subject is in its own fact]")
	}
	return e
}

// entryHead names the touch, its time, its writer and the state it was left in.
func entryHead(a commonapi.Activity, loc *time.Location) homereview.Entry {
	label := entryLabel(a)
	e := homereview.Entry{
		Record: a.Id.String(), Head: label + " " + entryTime(a, loc) + ", " + string(a.Kind) + writerName(a),
		Keep: label == entryReceived || label == entryNote || label == entryDealRoom,
	}
	if a.MeetingStatus != nil {
		e.Head += " status=" + string(*a.MeetingStatus)
	}
	if a.CallOutcome != nil {
		e.Head += " outcome=" + string(*a.CallOutcome)
	}
	return e
}

// readMail takes a mail's words from its preview, except a buyer's, names the
// other party, and files the fact under the mail's thread.
func readMail(f *homereview.Fact, e *homereview.Entry, a commonapi.Activity, role touchRole, detail string) string {
	mail := a.EmailSummary
	if preview := optional.OrEmpty(mail.Preview); preview != "" && role != touchBuyer {
		detail = preview
	}
	if counterparty := optional.OrEmpty(mail.Counterparty); counterparty != "" && counterparty != authorName(a) {
		e.Head += ", counterparty " + counterparty
	}
	if f.Thread == "" {
		f.Thread = optional.OrEmpty(a.ThreadKey)
	}
	return detail
}

// ownWords drops what a message quotes from earlier ones.
func ownWords(a commonapi.Activity, detail string) string {
	switch {
	case a.Kind == commonapi.ActivityKindEmail || a.Kind == commonapi.ActivityKindMessage:
		return textlang.OwnWords(detail)
	case optional.OrEmpty(a.SourceSystem) == provenance.WebFormSource:
		// The form marks each line of the visitor's text as quoted, so the
		// mail reader would drop the whole enquiry.
		return strings.TrimSpace(quoteMark.ReplaceAllString(detail, ""))
	}
	return detail
}

// entryText puts the subject before the words unless they already start with it.
func entryText(detail, subject string) string {
	text := values.CollapseSpace(linkText.ReplaceAllString(detail, "[link]"))
	if subject = values.CollapseSpace(subject); subject != "" && !strings.HasPrefix(text, subject) {
		text = dealstatus.Clip(subject, 120) + ". " + text
	}
	return textcut.HeadTail(text, touchRunes)
}

// justHeld says a meeting or call took place in the last week. Its recap lists
// who does what next, often after the part about the talk itself.
func justHeld(a commonapi.Activity, now time.Time) bool {
	switch a.Kind {
	case commonapi.ActivityKindMeeting:
		if a.MeetingStatus == nil || *a.MeetingStatus != commonapi.ActivityMeetingStatusHeld {
			return false
		}
	case commonapi.ActivityKindCall:
	default:
		return false
	}
	return !a.OccurredAt.After(now) && now.Sub(a.OccurredAt) < recapDays*24*time.Hour
}

// entryTime states a timed touch on the reader's clock; a day entry names only
// its date.
func entryTime(a commonapi.Activity, loc *time.Location) string {
	if delivery := deliveryOf(a); delivery != nil && delivery.SentByHandAt != nil {
		a.OccurredAt = *delivery.SentByHandAt
	}
	if occurredday.IsDay(a.OccurredPrecision) {
		return occurredday.When(occurredday.Moment{At: a.OccurredAt, DateOnly: true})
	}
	return a.OccurredAt.In(loc).Format(clockMinute)
}

// authorName is the display name of whoever wrote the activity, if known.
func authorName(a commonapi.Activity) string {
	if a.Voice == nil || a.Voice.Author == nil {
		return ""
	}
	return optional.OrEmpty(a.Voice.Author.DisplayName)
}

// writerName names who wrote a touch from its recorded author, never from the
// words of the text.
func writerName(a commonapi.Activity) string {
	if a.RecordedByAgent != nil && *a.RecordedByAgent {
		return " recorded by an AI assistant"
	}
	if a.Voice == nil || a.Voice.Author == nil {
		return ""
	}
	author := a.Voice.Author
	name := optional.OrEmpty(author.DisplayName)
	switch {
	case author.IsReader:
		return " by you"
	case name == "":
		return ""
	case author.Kind == commonapi.ActivityAuthorKindColleague:
		return " by " + name + " (colleague)"
	case author.Kind == commonapi.ActivityAuthorKindUnresolved:
		return " by " + name + " (not a known contact)"
	}
	return " by " + name
}
