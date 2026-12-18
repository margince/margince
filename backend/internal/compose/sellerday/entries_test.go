// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func touchAt(kind crmcontracts.ActivityKind, direction crmcontracts.ActivityDirection, at time.Time, body string) crmcontracts.Activity {
	return crmcontracts.Activity{Id: openapi_types.UUID(ids.NewV7()), Kind: kind, Direction: &direction, OccurredAt: at, Body: &body}
}

// Our own later mail must not hide the last message the buyer sent, and notes
// and tasks have places of their own.
func TestADealKeepsTheLastReceivedMessageUnderOurLaterMail(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	in, out := crmcontracts.ActivityDirectionInbound, crmcontracts.ActivityDirectionOutbound
	history := []crmcontracts.Activity{touchAt(crmcontracts.ActivityKindEmail, in, at, "Not before 20 January, please.")}
	for i := range 4 {
		history = append(history, touchAt(crmcontracts.ActivityKindEmail, out, at.Add(time.Duration(i+1)*time.Hour), "Following up."))
	}
	for i := range 3 {
		history = append(history,
			touchAt(crmcontracts.ActivityKindNote, out, at.Add(time.Duration(10+i)*time.Hour), "Call notes."),
			touchAt(crmcontracts.ActivityKindTask, out, at.Add(time.Duration(20+i)*time.Hour), "Send the plan."))
	}
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), at, history, nil, nil, nil, time.UTC, time.UTC))
	if !strings.Contains(text, "Not before 20 January") || !strings.Contains(text, "last message received 2026-01-05T09:00,") {
		t.Errorf("the last received message was pushed out: %s", text)
	}
	if got := strings.Count(text, "\nSENT"); got != 3 {
		t.Errorf("%d of our mails shown, want the newest 3", got)
	}
	if strings.Count(text, "\nNOTE") != newestNotes || strings.Count(text, "\nTASK") != newestTasks {
		t.Errorf("notes or tasks outside their places: %s", text)
	}
}

// Mail only members of the team took part in is INTERNAL whichever way it
// went. A colleague's mail never stands as our last word to the buyer.
func TestMailBetweenColleaguesIsNeverOurLastWordToTheBuyer(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	in, out := crmcontracts.ActivityDirectionInbound, crmcontracts.ActivityDirectionOutbound
	ours := touchAt(crmcontracts.ActivityKindEmail, out, at, "Here is the offer.")
	asked := touchAt(crmcontracts.ActivityKindEmail, out, at.Add(time.Hour), "Can you check the price?")
	answered := touchAt(crmcontracts.ActivityKindEmail, in, at.Add(2*time.Hour), "The price is fine.")
	team := teamMail{ids.UUID(asked.Id): true, ids.UUID(answered.Id): true}
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), at, []crmcontracts.Activity{ours, asked, answered}, nil, team, nil, time.UTC, time.UTC))
	if !strings.Contains(text, "last message received none in the last 25 entries, sent 2026-01-05T09:00") {
		t.Errorf("a colleague's mail stood as the last exchange with the buyer: %s", text)
	}
	if strings.Count(text, "\n"+entryInternal+" ") != 2 || strings.Count(text, "\n"+entrySent+" ") != 1 {
		t.Errorf("want two INTERNAL entries and one SENT: %s", text)
	}
}

// The task cap holds done tasks only: an open one can be a colleague's promise
// that has no fact of its own.
func TestAnOpenTaskStaysPastTheTaskCap(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	out := crmcontracts.ActivityDirectionOutbound
	open, done := false, true
	promise := touchAt(crmcontracts.ActivityKindTask, out, at, "Send the signed quote.")
	promise.IsDone = &open
	history := []crmcontracts.Activity{promise}
	for i := range newestTasks {
		task := touchAt(crmcontracts.ActivityKindTask, out, at.Add(time.Duration(i+1)*time.Hour), "Book the room.")
		task.IsDone = &done
		history = append(history, task)
	}
	if text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), at, history, nil, nil, nil, time.UTC, time.UTC)); !strings.Contains(text, "Send the signed quote.") {
		t.Errorf("an open task was cut by the cap on done ones: %s", text)
	}
}

// The label of a touch comes from recorded fields, so a mail that never left is
// not read as one the buyer left unanswered.
func TestATouchIsLabelledFromItsRecordedFields(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	out := crmcontracts.ActivityDirectionOutbound
	room, form := provenance.DealRoomSource, provenance.WebFormSource
	note := touchAt(crmcontracts.ActivityKindNote, out, at, "")
	roomNote, formNote := note, note
	roomNote.SourceSystem, formNote.SourceSystem = &room, &form
	bounced := storedMail("Offer", "Here is the offer.")
	bounced.EmailSummary.Delivery = &crmcontracts.EmailDelivery{State: crmcontracts.EmailDeliveryStateBounced}
	parked := storedMail("Offer", "Here is the offer.")
	parked.EmailSummary.Delivery = &crmcontracts.EmailDelivery{State: crmcontracts.EmailDeliveryStateParked}
	chat := touchAt(crmcontracts.ActivityKindMessage, out, at, "")
	chat.MessageDelivery = &crmcontracts.EmailDelivery{State: crmcontracts.EmailDeliveryStatePending}
	byHand := storedMail("Offer", "Here is the offer.")
	byHand.EmailSummary.Delivery = &crmcontracts.EmailDelivery{State: crmcontracts.EmailDeliveryStateParked, ReasonCode: new(deliveryreason.SentByHand)}
	call := touchAt(crmcontracts.ActivityKindCall, crmcontracts.ActivityDirectionInbound, at, "")
	for want, a := range map[string]crmcontracts.Activity{
		entryNote: note, entryDealRoom: roomNote, entryReceived: formNote, entrySent: storedMail("Offer", "Here is the offer."),
		"SENT, BOUNCED": bounced, "NOT SENT, STOPPED": parked, "NOT SENT YET": chat, entryByHand: byHand,
		"CALL, INBOUND": call,
	} {
		if got := entryLabel(a); got != want {
			t.Errorf("label %q, want %q", got, want)
		}
	}
}

func TestALinkInAMessageIsNamedNotCopied(t *testing.T) {
	t.Parallel()
	mail := storedMail("Slides", "The deck is at https://example.test/very/long/tracking?id=123 for review.")
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []crmcontracts.Activity{mail}, nil, nil, nil, time.UTC, time.UTC))
	if strings.Contains(text, "example.test") || !strings.Contains(text, "The deck is at [link] for review.") ||
		!strings.Contains(text, "received none in the last 25 entries") {
		t.Fatalf("the link reached the reviewer: %s", text)
	}
}

// Among leads owed a first reply, the most overdue is read first.
func TestTheMostOverdueEnquiryIsReadFirst(t *testing.T) {
	t.Parallel()
	soon, late := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC), time.Date(2026, 1, 8, 9, 0, 0, 0, time.UTC)
	leads := []contacts.HomeLead{
		{Name: "quiet"},
		{Name: "later", OwesReply: true, Deadline: &late},
		{Name: "no deadline", OwesReply: true},
		{Name: "overdue", OwesReply: true, Deadline: &soon},
	}
	var order []string
	for _, l := range urgentFirst(leads) {
		order = append(order, l.Name)
	}
	if got := strings.Join(order, ","); got != "overdue,later,no deadline,quiet" {
		t.Fatalf("lead order %s", got)
	}
}

// Two enquiries due at once are read newest exchange first, as quiet leads are.
func TestEnquiriesDueAtOnceAreReadNewestFirst(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	older, newer := due.Add(-72*time.Hour), due.Add(-2*time.Hour)
	leads := []contacts.HomeLead{
		{Name: "older", OwesReply: true, Deadline: &due, LastInboundAt: &older},
		{Name: "newer", OwesReply: true, Deadline: &due, LastInboundAt: &newer},
	}
	if first := urgentFirst(leads)[0].Name; first != "newer" {
		t.Fatalf("%s read first", first)
	}
}

// A mail the seller sent by hand is a mail sent, dated when it left.
func TestAMailSentByHandIsTheLastMailSent(t *testing.T) {
	t.Parallel()
	left := time.Date(2026, 1, 6, 14, 30, 0, 0, time.UTC)
	byHand := storedMail("Offer", "Here is the offer.")
	byHand.EmailSummary.Delivery = &crmcontracts.EmailDelivery{
		State: crmcontracts.EmailDeliveryStateParked, ReasonCode: new(deliveryreason.SentByHand), SentByHandAt: &left,
	}
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), left, []crmcontracts.Activity{byHand}, nil, nil, nil, time.UTC, time.UTC))
	if !strings.Contains(text, "sent 2026-01-06T14:30") {
		t.Fatalf("the hand-sent mail is not the last sent: %s", text)
	}
}

// A mail staged before the buyer's answer but sent by hand after it is listed
// and dated by when it left.
func TestAMailSentByHandStandsWhereItLeft(t *testing.T) {
	t.Parallel()
	left := time.Date(2026, 1, 6, 14, 30, 0, 0, time.UTC)
	byHand := storedMail("Offer", "Here is the offer.")
	byHand.OccurredAt = left.AddDate(0, 0, -3)
	byHand.EmailSummary.Delivery = &crmcontracts.EmailDelivery{
		State: crmcontracts.EmailDeliveryStateParked, ReasonCode: new(deliveryreason.SentByHand), SentByHandAt: &left,
	}
	inbound := crmcontracts.ActivityDirectionInbound
	answer := crmcontracts.Activity{
		Id: openapi_types.UUID(ids.NewV7()), Kind: crmcontracts.ActivityKindEmail, Direction: &inbound,
		OccurredAt: left.AddDate(0, 0, -1), Subject: new("Question"), Body: new("Does it include setup?"),
	}
	answer.EmailSummary = activities.RowEmailSummary(answer)
	fact := reviewDeal(deals.HomeDeal{}, ids.NewV7(), left, []crmcontracts.Activity{answer, byHand}, nil, nil, nil, time.UTC, time.UTC)
	if len(fact.Entries) != 2 || !strings.HasPrefix(fact.Entries[0].Head, "SENT BY HAND 2026-01-06T14:30") {
		t.Fatalf("the hand-sent mail is not listed first at its send time: %+v", fact.Entries)
	}
}

// The steps the reader took on stand late in a recap, so a meeting just held is
// read to them. An old or cancelled one is not, because it would fill the day.
func TestAMeetingJustHeldIsReadToItsActionList(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 8, 9, 0, 0, 0, time.UTC)
	held, cancelled := crmcontracts.ActivityMeetingStatusHeld, crmcontracts.ActivityMeetingStatusCanceled
	recap := strings.Repeat("They showed us how the line works today. ", 70) + "Next: you send the safety form. " + strings.Repeat("The others join later. ", 25)
	for name, c := range map[string]struct {
		at     time.Time
		status crmcontracts.ActivityMeetingStatus
		open   bool
	}{
		"yesterday": {now.AddDate(0, 0, -1), held, true}, "last month": {now.AddDate(0, -1, 0), held, false},
		"cancelled": {now.AddDate(0, 0, -1), cancelled, false}, "later today": {now.Add(time.Hour), held, false},
	} {
		meeting := crmcontracts.Activity{Id: openapi_types.UUID(ids.NewV7()), Kind: crmcontracts.ActivityKindMeeting, OccurredAt: c.at, MeetingStatus: &c.status, Body: &recap}
		fact := reviewDeal(deals.HomeDeal{}, ids.NewV7(), now, []crmcontracts.Activity{meeting}, nil, nil, nil, time.UTC, time.UTC)
		if fact.Entries[0].Open != c.open || !strings.Contains(fact.Entries[0].Text, "you send the safety form") {
			t.Errorf("%s: open=%t, text %q", name, fact.Entries[0].Open, fact.Entries[0].Text)
		}
	}
}

func TestAMailNamesItsWriterOnce(t *testing.T) {
	t.Parallel()
	mail := storedMail("Offer", "Here is the offer.")
	mail.EmailSummary.Counterparty = new("Ana Berg")
	mail.Voice = &crmcontracts.ActivityVoice{Author: &crmcontracts.ActivityAuthor{Kind: crmcontracts.ActivityAuthorKindUnresolved, DisplayName: new("Ana Berg")}}
	var f homereview.Fact
	if head := touchEntry(&f, mail, touchText, nil, time.UTC).Head; strings.Count(head, "Ana Berg") != 1 {
		t.Errorf("head %q", head)
	}
	mail.Voice.Author.DisplayName = new("Ana")
	if head := touchEntry(&f, mail, touchText, nil, time.UTC).Head; !strings.Contains(head, "counterparty Ana Berg") {
		t.Errorf("another writer hid who the mail is with: %q", head)
	}
}

// A website form marks every line of its visitor's text as quoted. It is still
// the visitor's own request, and the lead's only evidence.
func TestAWebsiteEnquiryKeepsItsText(t *testing.T) {
	t.Parallel()
	form := touchAt(crmcontracts.ActivityKindNote, crmcontracts.ActivityDirectionInbound, time.Time{}, "> Hello, we need twelve level sensors.\n>\n> Company: Feldt")
	form.SourceSystem = new(provenance.WebFormSource)
	lead := homereview.Fact{Kind: leadKind}
	touchEntry(&lead, form, touchBuyer, nil, time.UTC)
	if len(lead.BuyerEvidence) != 1 || lead.BuyerEvidence[0] != "Hello, we need twelve level sensors.\n\nCompany: Feldt" {
		t.Fatalf("buyer evidence %q", lead.BuyerEvidence)
	}
}
