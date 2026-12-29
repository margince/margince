// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/margince/margince/backend/internal/platform/mailresend"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/deliverystop"
)

// The delivery states another query tests for.
const (
	deliveryStateSent           = "sent"
	deliveryStateSentByHand     = "sent_by_hand"
	deliveryStatePrivacyStopped = "privacy_stopped"
)

// currentDeliverySQL is the delivery a fired message stands on: the one its
// fire staged, or the repeat "Send again" made of it. resent_from is unique
// (comms_outbound_resent_from_uq), and a repeat is not repeated, so one hop
// is the whole chain.
const currentDeliverySQL = `COALESCE(
	(SELECT r.id FROM comms_outbound r WHERE r.resent_from = scheduled_send.delivery_id),
	scheduled_send.delivery_id)`

// An empty id counts: a provider may accept a message and answer with none.
func providerHasItSQL(delivery string) string {
	return `(` + delivery + `.status = 'sent' OR (` + delivery + `.status = 'parked' AND ` + delivery + `.provider_message_id IS NOT NULL))`
}

// A privacy scrub clears reason. A sender's stop still shows by its cancelled message.
// A resumed send keeps its hand-sent copy, so without a reason it reads as the privacy stop.
var deliveryStateSQL = `(SELECT CASE
	WHEN ` + providerHasItSQL("o") + ` THEN '` + deliveryStateSent + `'
	WHEN o.status = 'pending' THEN 'in_progress'
	WHEN o.parked_at IS NOT NULL THEN 'parked'
	WHEN o.reason = '` + deliveryreason.SentByHand + `' THEN '` + deliveryStateSentByHand + `'
	WHEN o.reason = '` + deliverystop.SenderReason + `' OR (scheduled_send.status = 'cancelled'
		AND o.reason IS NULL AND o.sent_by_hand_activity_id IS NULL) THEN 'stopped_by_sender'
	ELSE '` + deliveryStatePrivacyStopped + `' END
	FROM comms_outbound o WHERE o.id = ` + currentDeliverySQL + `)`

const deliveryOutcomeExpr = `(SELECT o.reason FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'parked' AND o.parked_at IS NOT NULL) AS delivery_outcome`

const deliverySentAtSQL = `(SELECT o.sent_at FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'sent')`

// How far the current delivery got. Every attempt commits handover_at before
// it calls the provider. A provider whose retries cannot detect a prior send
// also gets inflight_at. The reason is the sentence the latest failed attempt
// recorded, and it means nothing once the delivery closed.
const deliveryAttemptsExpr = `(SELECT o.attempts FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + `) AS delivery_attempts`

const deliveryHandoverExpr = `(SELECT o.handover_at IS NOT NULL OR o.inflight_at IS NOT NULL FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + `) AS delivery_handover_started`

const deliveryFaultExpr = `(SELECT o.reason FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'pending') AS delivery_last_fault`

// The saved copy of the message on its current delivery.
const deliveryActivitySQL = `COALESCE((SELECT o.activity_id FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + `), scheduled_send.activity_id)`

// deliveryGaveUpSQL is true when the message's current delivery was given up on.
const deliveryGaveUpSQL = `EXISTS (SELECT 1 FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'parked' AND o.parked_at IS NOT NULL)`

// deliveryParkedSQL is true for a fired message whose current delivery was
// given up on. Nothing is left in flight, so it may be discarded.
const deliveryParkedSQL = `status = 'released' AND ` + deliveryGaveUpSQL

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// sendAgainSQL is true when the caller may send the fired message's parked
// delivery again. The send-again write reads the same rule. A discarded
// message is closed and is not sent again.
func sendAgainSQL(ctx context.Context, arg func(any) int) string {
	rule := mailresend.Parked(ctx, "o", "a", arg)
	return `scheduled_send.status = 'released' AND EXISTS (SELECT 1 FROM comms_outbound o ` + rule.JoinSQL() + `
	 WHERE o.id = scheduled_send.delivery_id AND ` + rule.EligibleSQL() + `)`
}
