// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"strings"
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/margince/margince/backend/internal/compose/attention"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/deals"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/provenance"
)

func touchAt(kind commonapi.ActivityKind, direction commonapi.ActivityDirection, at time.Time, body string) commonapi.Activity {
	return commonapi.Activity{Id: openapi_types.UUID(ids.NewV7()), Kind: kind, Direction: &direction, OccurredAt: at, Body: &body}
}

// Our own later mail must not hide the last message the buyer sent, and notes
// and tasks have places of their own.
func TestADealKeepsTheLastReceivedMessageUnderOurLaterMail(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	in, out := commonapi.ActivityDirectionInbound, commonapi.ActivityDirectionOutbound
	history := []commonapi.Activity{touchAt(commonapi.ActivityKindEmail, in, at, "Not before 20 January, please.")}
	for i := range 4 {
		history = append(history, touchAt(commonapi.ActivityKindEmail, out, at.Add(time.Duration(i+1)*time.Hour), "Following up."))
	}
	for i := range 3 {
		history = append(history,
			touchAt(commonapi.ActivityKindNote, out, at.Add(time.Duration(10+i)*time.Hour), "Call notes."),
			touchAt(commonapi.ActivityKindTask, out, at.Add(time.Duration(20+i)*time.Hour), "Send the plan."))
	}
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), at, history, nil, nil, time.UTC, time.UTC))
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

// The task cap holds done tasks only: an open one can be a colleague's promise
// that has no fact of its own.
func TestAnOpenTaskStaysPastTheTaskCap(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	out := commonapi.ActivityDirectionOutbound
	open, done := false, true
	promise := touchAt(commonapi.ActivityKindTask, out, at, "Send the signed quote.")
	promise.IsDone = &open
	history := []commonapi.Activity{promise}
	for i := range newestTasks {
		task := touchAt(commonapi.ActivityKindTask, out, at.Add(time.Duration(i+1)*time.Hour), "Book the room.")
		task.IsDone = &done
		history = append(history, task)
	}
	if text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), at, history, nil, nil, time.UTC, time.UTC)); !strings.Contains(text, "Send the signed quote.") {
		t.Errorf("an open task was cut by the cap on done ones: %s", text)
	}
}

// The label of a touch comes from recorded fields, so a mail that never left is
// not read as one the buyer left unanswered.
func TestATouchIsLabelledFromItsRecordedFields(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	out := commonapi.ActivityDirectionOutbound
	room, form := provenance.DealRoomSource, provenance.WebFormSource
	note := touchAt(commonapi.ActivityKindNote, out, at, "")
	roomNote, formNote := note, note
	roomNote.SourceSystem, formNote.SourceSystem = &room, &form
	bounced := storedMail("Offer", "Here is the offer.")
	bounced.EmailSummary.Delivery = &commonapi.EmailDelivery{State: commonapi.EmailDeliveryStateBounced}
	parked := storedMail("Offer", "Here is the offer.")
	parked.EmailSummary.Delivery = &commonapi.EmailDelivery{State: commonapi.EmailDeliveryStateParked}
	chat := touchAt(commonapi.ActivityKindMessage, out, at, "")
	chat.MessageDelivery = &commonapi.EmailDelivery{State: commonapi.EmailDeliveryStatePending}
	byHand := storedMail("Offer", "Here is the offer.")
	byHand.EmailSummary.Delivery = &commonapi.EmailDelivery{State: commonapi.EmailDeliveryStateParked, ReasonCode: new(deliveryreason.SentByHand)}
	call := touchAt(commonapi.ActivityKindCall, commonapi.ActivityDirectionInbound, at, "")
	for want, a := range map[string]commonapi.Activity{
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
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), time.Time{}, []commonapi.Activity{mail}, nil, nil, time.UTC, time.UTC))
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
	for _, l := range attention.ReviewLeadOrder(leads, late) {
		order = append(order, l.Name)
	}
	if got := strings.Join(order, ","); got != "overdue,later,no deadline,quiet" {
		t.Fatalf("lead order %s", got)
	}
}

// Two enquiries due at once are read newest exchange first.
func TestEnquiriesDueAtOnceAreReadNewestFirst(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)
	older, newer := due.Add(-72*time.Hour), due.Add(-2*time.Hour)
	leads := []contacts.HomeLead{
		{Name: "older", OwesReply: true, Deadline: &due, LastInboundAt: &older},
		{Name: "newer", OwesReply: true, Deadline: &due, LastInboundAt: &newer},
	}
	if first := attention.ReviewLeadOrder(leads, due)[0].Name; first != "newer" {
		t.Fatalf("%s read first", first)
	}
}

// A mail the seller sent by hand is a mail sent, dated when it left.
func TestAMailSentByHandIsTheLastMailSent(t *testing.T) {
	t.Parallel()
	left := time.Date(2026, 1, 6, 14, 30, 0, 0, time.UTC)
	byHand := storedMail("Offer", "Here is the offer.")
	byHand.EmailSummary.Delivery = &commonapi.EmailDelivery{
		State: commonapi.EmailDeliveryStateParked, ReasonCode: new(deliveryreason.SentByHand), SentByHandAt: &left,
	}
	text := factText(reviewDeal(deals.HomeDeal{}, ids.NewV7(), left, []commonapi.Activity{byHand}, nil, nil, time.UTC, time.UTC))
	if !strings.Contains(text, "sent 2026-01-06T14:30") {
		t.Fatalf("the hand-sent mail is not the last sent: %s", text)
	}
}

// The steps the reader took on stand late in a recap, so a meeting just held is
// read to them. An old or cancelled one is not, because it would fill the day.
func TestAMeetingJustHeldIsReadToItsActionList(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 8, 9, 0, 0, 0, time.UTC)
	held, cancelled := commonapi.ActivityMeetingStatusHeld, commonapi.ActivityMeetingStatusCanceled
	recap := strings.Repeat("They showed us how the line works today. ", 70) + "Next: you send the safety form. " + strings.Repeat("The others join later. ", 25)
	for name, c := range map[string]struct {
		at     time.Time
		status commonapi.ActivityMeetingStatus
		open   bool
	}{
		"yesterday": {now.AddDate(0, 0, -1), held, true}, "last month": {now.AddDate(0, -1, 0), held, false},
		"cancelled": {now.AddDate(0, 0, -1), cancelled, false}, "later today": {now.Add(time.Hour), held, false},
	} {
		meeting := commonapi.Activity{Id: openapi_types.UUID(ids.NewV7()), Kind: commonapi.ActivityKindMeeting, OccurredAt: c.at, MeetingStatus: &c.status, Body: &recap}
		fact := reviewDeal(deals.HomeDeal{}, ids.NewV7(), now, []commonapi.Activity{meeting}, nil, nil, time.UTC, time.UTC)
		if fact.Entries[0].Open != c.open || !strings.Contains(fact.Entries[0].Text, "you send the safety form") {
			t.Errorf("%s: open=%t, text %q", name, fact.Entries[0].Open, fact.Entries[0].Text)
		}
	}
}

func TestAMailNamesItsWriterOnce(t *testing.T) {
	t.Parallel()
	mail := storedMail("Offer", "Here is the offer.")
	mail.EmailSummary.Counterparty = new("Ana Berg")
	mail.Voice = &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{Kind: commonapi.ActivityAuthorKindUnresolved, DisplayName: new("Ana Berg")}}
	var f homereview.Fact
	if head := touchEntry(&f, mail, touchText, time.UTC).Head; strings.Count(head, "Ana Berg") != 1 {
		t.Errorf("head %q", head)
	}
	mail.Voice.Author.DisplayName = new("Ana")
	if head := touchEntry(&f, mail, touchText, time.UTC).Head; !strings.Contains(head, "counterparty Ana Berg") {
		t.Errorf("another writer hid who the mail is with: %q", head)
	}
}

// A website form marks every line of its visitor's text as quoted. It is still
// the visitor's own request, and the lead's only evidence.
func TestAWebsiteEnquiryKeepsItsText(t *testing.T) {
	t.Parallel()
	form := touchAt(commonapi.ActivityKindNote, commonapi.ActivityDirectionInbound, time.Time{}, "> Hello, we need twelve level sensors.\n>\n> Company: Feldt")
	form.SourceSystem = new(provenance.WebFormSource)
	lead := homereview.Fact{Kind: leadKind}
	touchEntry(&lead, form, touchBuyer, time.UTC)
	if len(lead.BuyerEvidence) != 1 || lead.BuyerEvidence[0] != "Hello, we need twelve level sensors.\n\nCompany: Feldt" {
		t.Fatalf("buyer evidence %q", lead.BuyerEvidence)
	}
}

func TestQuietDealRequiresOlderUnsharedWorkByOthers(t *testing.T) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	reader, owner := ids.NewV7(), ids.NewV7()
	d := deals.HomeDeal{ID: ids.NewV7(), CompanyOwnerID: &reader, OwnerID: &owner}
	note := touchAt(commonapi.ActivityKindNote, commonapi.ActivityDirectionInbound, now.AddDate(0, 0, -10), "Budget frozen")
	filings := map[ids.UUID]filing{ids.UUID(note.Id): {count: 1}}
	eligible := func() bool { return quietDeal(d, reader, now, []commonapi.Activity{note}, filings) }
	if !eligible() {
		t.Fatal("quiet account not eligible")
	}
	note.Voice = &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{IsReader: true}}
	if eligible() {
		t.Fatal("reader wrote the note")
	}
	note.Voice = nil
	note.Kind = commonapi.ActivityKindTask
	if eligible() {
		t.Fatal("task omitted")
	}
	note.Kind = commonapi.ActivityKindNote
	filings[ids.UUID(note.Id)] = filing{count: 2}
	if eligible() {
		t.Fatal("shared activity omitted")
	}
	filings[ids.UUID(note.Id)] = filing{count: 1}
	note.OccurredAt = now.AddDate(0, 0, -7)
	if eligible() {
		t.Fatal("recent note omitted")
	}
	note.OccurredAt = now.AddDate(0, 0, -10)
	d.OwnerID = &reader
	if eligible() {
		t.Fatal("reader-owned deal omitted")
	}
}

func TestAQuietDealCountsWholeDaysWhenMidnightIsSkipped(t *testing.T) {
	t.Parallel()
	zone, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	reader, owner := ids.NewV7(), ids.NewV7()
	d := deals.HomeDeal{ID: ids.NewV7(), CompanyOwnerID: &reader, OwnerID: &owner}
	note := touchAt(commonapi.ActivityKindNote, commonapi.ActivityDirectionInbound, time.Date(2026, 9, 5, 23, 30, 0, 0, zone), "Budget frozen")
	filings := map[ids.UUID]filing{ids.UUID(note.Id): {count: 1}}
	if !quietDeal(d, reader, time.Date(2026, 9, 13, 12, 0, 0, 0, zone), []commonapi.Activity{note}, filings) {
		t.Fatal("a note from the evening before the window kept the deal out")
	}
}

func TestAgeAloneCannotMakeMailBackground(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	mail := touchAt(commonapi.ActivityKindEmail, commonapi.ActivityDirectionInbound, now.AddDate(0, 0, -31), "Can you deliver?")
	if backgroundTouch(mail, now) {
		t.Fatal("unclassified mail shortened")
	}
	mail.Voice = &commonapi.ActivityVoice{Author: &commonapi.ActivityAuthor{}}
	mail.EmailSummary = &commonapi.EmailSummary{Move: commonapi.EmailSummaryMoveNeedsReply}
	if backgroundTouch(mail, now) {
		t.Fatal("still waiting for our answer")
	}
	mail.EmailSummary.Move = commonapi.EmailSummaryMoveNone
	if !backgroundTouch(mail, now) {
		t.Fatal("old quiet mail took space from current work")
	}
	mail.EmailSummary.Move = commonapi.EmailSummaryMoveWaitingForThem
	if backgroundTouch(mail, now) {
		t.Fatal("still waiting for their reply")
	}
}
