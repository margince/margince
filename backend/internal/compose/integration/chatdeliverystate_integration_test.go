// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"testing"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/comms"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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
	var delivery ids.UUID
	if err := database.WithTx(d.author, d.Pool, func(tx pgx.Tx) error {
		var txErr error
		delivery, txErr = d.comms.StageChannelTx(d.author, tx, comms.StageChannelInput{
			ActivityID: ids.From[ids.ActivityKind](activity), Provider: "whatsapp",
			Recipient: connector.ChannelIdentity{Provider: "whatsapp", ChannelUserID: "491701234567"},
			Body:      "Okie la!", ConsentPurpose: "transactional",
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
