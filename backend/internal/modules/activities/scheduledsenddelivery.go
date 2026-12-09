// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"

	"github.com/margince/margince/backend/internal/platform/mailresend"
)

// currentDeliverySQL is the delivery a fired message stands on: the one its
// fire staged or, once "Send again" repeated that one, the repeat. A delivery
// is repeated at most once (comms_outbound_resent_from_uq), so one hop is the
// whole chain.
const currentDeliverySQL = `COALESCE(
	(SELECT r.id FROM comms_outbound r WHERE r.resent_from = scheduled_send.delivery_id),
	scheduled_send.delivery_id)`

// The delivery's state, read where the delivery keeps it. A parked row counts
// as a failure only with parked_at set. An erasure or a restriction parks a
// send too, and that is not a message that went wrong.
const deliveryStateExpr = `(SELECT CASE
	WHEN o.status = 'sent' THEN 'sent'
	WHEN o.status = 'parked' AND o.parked_at IS NOT NULL THEN 'parked'
	ELSE 'in_progress' END
	FROM comms_outbound o WHERE o.id = ` + currentDeliverySQL + `) AS delivery_status`

const deliveryOutcomeExpr = `(SELECT o.reason FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'parked' AND o.parked_at IS NOT NULL) AS delivery_outcome`

const deliverySentAtExpr = `(SELECT o.sent_at FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'sent') AS sent_at`

// The saved copy of the message on its current delivery.
const deliveryActivityExpr = `COALESCE((SELECT o.activity_id FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + `), activity_id) AS activity_id`

// deliveryParkedSQL is true for a fired message whose current delivery the
// send checks gave up on: nothing is left in flight, so it may be discarded.
const deliveryParkedSQL = `status = 'released' AND EXISTS (SELECT 1 FROM comms_outbound o
	WHERE o.id = ` + currentDeliverySQL + ` AND o.status = 'parked' AND o.parked_at IS NOT NULL)`

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// sendAgainSQL is true when the caller may send the fired message's parked
// delivery again, under the one rule the send-again write also reads. A
// discarded message is closed and is not sent again.
func sendAgainSQL(ctx context.Context, arg func(any) int) string {
	rule := mailresend.Parked(ctx, "o", "a", arg)
	return `scheduled_send.status = 'released' AND EXISTS (SELECT 1 FROM comms_outbound o ` + rule.JoinSQL() + `
	 WHERE o.id = scheduled_send.delivery_id AND ` + rule.EligibleSQL() + `)`
}
