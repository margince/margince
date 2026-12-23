// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package activityvisibility

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// chatMessage logs one WhatsApp message with the contact on one chat.
func (d *deliveryEnv) chatMessage(t *testing.T, direction string) ids.UUID {
	t.Helper()
	body := "Okie la!"
	logged, _, err := d.Activities.LogActivity(d.author, activities.LogActivityInput{
		Kind: "message", Direction: &direction, Body: &body, Source: "manual",
		ChannelProvider: "whatsapp", ThreadKey: "whatsapp:chat-1",
		Links: []activities.ActivityLinkInput{{EntityType: "contact", EntityID: d.contact}},
	})
	if err != nil {
		t.Fatalf("logging the %s message: %v", direction, err)
	}
	return ids.UUID(logged.Id)
}

// stageChat hands a chat reply to the delivery machinery, as Reply from Margince does.
func (d *deliveryEnv) stageChat(t *testing.T, activity ids.UUID) ids.UUID {
	t.Helper()
	return d.stageChatAs(t, activity, ids.Nil)
}

// stageChatAs stages a chat reply that goes out as one business account's seat.
func (d *deliveryEnv) stageChatAs(t *testing.T, activity, connection ids.UUID) ids.UUID {
	t.Helper()
	var delivery ids.UUID
	if err := database.WithTx(d.author, d.Pool, func(tx pgx.Tx) error {
		var txErr error
		delivery, txErr = d.comms.StageChannelTx(d.author, tx, comms.StageChannelInput{
			ActivityID: ids.From[ids.ActivityKind](activity), Provider: "whatsapp",
			Recipient: connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "491701234567"},
			Body:      "Okie la!", ConsentPurpose: "transactional", ConnectionID: connection,
		})
		return txErr
	}); err != nil {
		t.Fatalf("staging the chat reply: %v", err)
	}
	return delivery
}

// chatDelivery reads the contact's timeline and answers one chat message's delivery.
func (d *deliveryEnv) chatDelivery(t *testing.T, activity ids.UUID) *crmcontracts.EmailDelivery {
	t.Helper()
	page, _, err := d.Activities.ListActivities(d.author, activities.ListActivitiesInput{
		EntityType: new("contact"), EntityID: &d.contact,
	})
	if err != nil {
		t.Fatalf("listing the timeline: %v", err)
	}
	for i := range page {
		if ids.UUID(page[i].Id) == activity {
			return page[i].MessageDelivery
		}
	}
	t.Fatalf("the chat message is not on the timeline")
	return nil
}

// A chat reply the provider refused reads as not sent, with the code the screen
// words. One it accepted reads as sent, and one captured from the chat carries
// no send of ours at all.
func TestTheTimelineTellsARefusedChatReplyFromASentOne(t *testing.T) {
	t.Parallel()
	d := setupDelivery(t)

	accepted := d.chatMessage(t, "outbound")
	if err := d.comms.RecordSent(d.author, d.stageChat(t, accepted),
		connector.SendReceipt{ProviderMessageID: "wamid.OK"}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	refused := d.chatMessage(t, "outbound")
	if err := d.comms.Park(d.author, d.stageChat(t, refused),
		"the messaging provider lets this sender message only the recipients on its allowed list, "+
			"and this recipient is not on it. Add them to the list in the provider's settings, or send from a number without one"); err != nil {
		t.Fatalf("parking: %v", err)
	}
	captured := d.chatMessage(t, "inbound")

	if sent := d.chatDelivery(t, accepted); sent == nil || sent.State != crmcontracts.EmailDeliveryStateSent {
		t.Fatalf("the accepted reply reported %v, want sent", sent)
	}
	held := d.chatDelivery(t, refused)
	if held == nil || held.State != crmcontracts.EmailDeliveryStateParked {
		t.Fatalf("the refused reply reported %v; the rep is told the customer got it", held)
	}
	if held.ReasonCode == nil || *held.ReasonCode != deliveryreason.RecipientNotAllowed {
		t.Errorf("reason code = %v, want %s", held.ReasonCode, deliveryreason.RecipientNotAllowed)
	}
	if none := d.chatDelivery(t, captured); none != nil {
		t.Errorf("a message captured from the chat reported %v; no send of ours carried it", none)
	}
}

// businessNumber connects one WhatsApp business number and returns its connection.
func (d *deliveryEnv) businessNumber(t *testing.T) ids.UUID {
	t.Helper()
	return ids.MustParse(d.WsScalar(t, `INSERT INTO capture_connection (provider, user_id, status, account_label)
		VALUES ('whatsapp', $1, 'connected', $2) RETURNING id::text`, d.Rep1, "wa-"+ids.NewV7().String()))
}

// A reply the provider took and later reported undelivered reads as bounced,
// with the refusal's own reason code. Only the report that names the number,
// the message and the customer marks it, and only once.
func TestAReplyReportedUndeliveredReadsAsNotDelivered(t *testing.T) {
	t.Parallel()
	d := setupDelivery(t)
	number := d.businessNumber(t)
	reply := d.chatMessage(t, "outbound")
	if err := d.comms.RecordSent(d.author, d.stageChatAs(t, reply, number),
		connector.SendReceipt{ProviderMessageID: "wamid.LATE"}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	reporter := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:whatsapp",
	}), ids.NewV7())
	report := comms.ChatUndelivered{
		Connection: number, Provider: "whatsapp", ProviderMessageID: "wamid.LATE",
		Recipient: "+491701234567", Cause: connector.ErrRecipientNotAllowed,
	}

	for name, mismatch := range map[string]func(*comms.ChatUndelivered){
		"another number":   func(r *comms.ChatUndelivered) { r.Connection = d.businessNumber(t) },
		"another message":  func(r *comms.ChatUndelivered) { r.ProviderMessageID = "wamid.OTHER" },
		"another customer": func(r *comms.ChatUndelivered) { r.Recipient = "491700000000" },
	} {
		other := report
		mismatch(&other)
		if marked, err := d.comms.RecordChatUndelivered(reporter, other); err != nil || marked {
			t.Errorf("a report naming %s marked=%v err=%v, want nothing marked", name, marked, err)
		}
	}
	if marked, err := d.comms.RecordChatUndelivered(reporter, report); err != nil || !marked {
		t.Fatalf("recording the report: marked=%v err=%v", marked, err)
	}
	if again, err := d.comms.RecordChatUndelivered(reporter, report); err != nil || again {
		t.Errorf("a second report marked=%v err=%v, want the first mark to stand alone", again, err)
	}

	got := d.chatDelivery(t, reply)
	if got == nil || got.State != crmcontracts.EmailDeliveryStateBounced {
		t.Fatalf("the reply reported %v, want bounced", got)
	}
	if got.ReasonCode == nil || *got.ReasonCode != deliveryreason.RecipientNotAllowed {
		t.Errorf("reason code = %v, want %s", got.ReasonCode, deliveryreason.RecipientNotAllowed)
	}
	if status := d.WsScalar(t, `SELECT status FROM comms_outbound WHERE provider_message_id = 'wamid.LATE'`); status != "sent" {
		t.Errorf("status = %q, want sent: the provider did take the reply", status)
	}
	if kept := d.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE provider_message_id = 'wamid.LATE'
		AND bounce_recipient IS NOT NULL`); kept != 0 {
		t.Errorf("the bounce copied the customer's number; erasure clears only channel_user_id")
	}
	if stops := d.WsCount(t, `SELECT count(*) FROM comms_outbound WHERE status = 'stopped'`); stops != 0 {
		t.Errorf("%d deliveries were stopped; a chat bounce stops no address", stops)
	}
}

// A report that comes during the handover, before the receipt, is asked for
// again. Once the receipt lands, the same report marks the reply.
func TestAReportAheadOfItsReceiptWaitsForIt(t *testing.T) {
	t.Parallel()
	d := setupDelivery(t)
	number := d.businessNumber(t)
	reply := d.chatMessage(t, "outbound")
	delivery := d.stageChatAs(t, reply, number)
	reporter := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:whatsapp",
	}), ids.NewV7())
	report := comms.ChatUndelivered{
		Connection: number, Provider: "whatsapp", ProviderMessageID: "wamid.EARLY",
		Recipient: "491701234567", Cause: connector.ErrRecipientNotAllowed,
	}

	if marked, err := d.comms.RecordChatUndelivered(reporter, report); err != nil || marked {
		t.Fatalf("before any handover marked=%v err=%v, want nothing to wait on", marked, err)
	}
	if err := d.comms.MarkHandover(d.author, delivery); err != nil {
		t.Fatalf("handing the reply over: %v", err)
	}
	if marked, err := d.comms.RecordChatUndelivered(reporter, report); !errors.Is(err, comms.ErrChatReceiptPending) || marked {
		t.Fatalf("during the handover marked=%v err=%v, want the report asked for again", marked, err)
	}
	if err := d.comms.RecordSent(d.author, delivery, connector.SendReceipt{ProviderMessageID: "wamid.EARLY"}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	if marked, err := d.comms.RecordChatUndelivered(reporter, report); err != nil || !marked {
		t.Fatalf("after the receipt marked=%v err=%v, want the reply marked", marked, err)
	}
	if got := d.chatDelivery(t, reply); got == nil || got.State != crmcontracts.EmailDeliveryStateBounced {
		t.Errorf("the reply reported %v, want bounced", got)
	}
}

// A failure the provider names no refusal for reads with the generic sentence.
func TestAnUndeliveredReplyWithNoNamedCauseSaysSo(t *testing.T) {
	t.Parallel()
	d := setupDelivery(t)
	number := d.businessNumber(t)
	reply := d.chatMessage(t, "outbound")
	if err := d.comms.RecordSent(d.author, d.stageChatAs(t, reply, number),
		connector.SendReceipt{ProviderMessageID: "wamid.LOST"}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	reporter := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:whatsapp",
	}), ids.NewV7())
	if marked, err := d.comms.RecordChatUndelivered(reporter, comms.ChatUndelivered{
		Connection: number, Provider: "whatsapp", ProviderMessageID: "wamid.LOST", Recipient: "491701234567",
	}); err != nil || !marked {
		t.Fatalf("recording the report: marked=%v err=%v", marked, err)
	}
	if got := d.chatDelivery(t, reply); got == nil || got.ReasonCode == nil || *got.ReasonCode != deliveryreason.Undelivered {
		t.Errorf("the reply reported %+v, want reason code %s", got, deliveryreason.Undelivered)
	}
}

// A chat reply to a number that is not on the network is a hard bounce. It
// makes no card on the mail bounce lane, which asks for a corrected address.
func TestAHardChatBounceStaysOffTheMailBounceLane(t *testing.T) {
	t.Parallel()
	d := setupDelivery(t)
	number := d.businessNumber(t)
	reply := d.chatMessage(t, "outbound")
	if err := d.comms.RecordSent(d.author, d.stageChatAs(t, reply, number),
		connector.SendReceipt{ProviderMessageID: "wamid.GONE"}); err != nil {
		t.Fatalf("recording the send: %v", err)
	}
	reporter := principal.WithCorrelationID(principal.WithActor(context.Background(), principal.Principal{
		Type: principal.PrincipalConnector, ID: "connector:whatsapp",
	}), ids.NewV7())
	if marked, err := d.comms.RecordChatUndelivered(reporter, comms.ChatUndelivered{
		Connection: number, Provider: "whatsapp", ProviderMessageID: "wamid.GONE",
		Recipient: "491701234567", Cause: connector.ErrRecipientUnreachable,
	}); err != nil || !marked {
		t.Fatalf("recording the report: marked=%v err=%v", marked, err)
	}
	if kind := d.WsScalar(t, `SELECT bounce_kind FROM comms_outbound WHERE provider_message_id = 'wamid.GONE'`); kind != "hard" {
		t.Fatalf("bounce kind = %q, want hard: the case below would prove nothing", kind)
	}
	if got := d.chatDelivery(t, reply); got == nil || got.ReasonCode == nil || *got.ReasonCode != deliveryreason.RecipientRefused {
		t.Errorf("the reply reported %+v, want reason code %s", got, deliveryreason.RecipientRefused)
	}
	cards, err := d.comms.HardBouncesFor(d.author, time.Time{}, 8)
	if err != nil {
		t.Fatalf("HardBouncesFor: %v", err)
	}
	if len(cards) != 0 {
		t.Errorf("the mail bounce lane carried %+v; it asks for an address a chat reply has no use for", cards)
	}
}
