// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The delivery's state, read where the delivery keeps it. A parked row counts
// as a failure only with parked_at set. An erasure or a restriction parks a
// send too, and that is not a message that went wrong.
const deliveryStateExpr = `(SELECT CASE
	WHEN o.status = 'sent' THEN 'sent'
	WHEN o.status = 'parked' AND o.parked_at IS NOT NULL THEN 'parked'
	ELSE 'in_progress' END
	FROM comms_outbound o WHERE o.id = scheduled_send.delivery_id) AS delivery_status`

const deliveryOutcomeExpr = `(SELECT o.reason FROM comms_outbound o
	WHERE o.id = scheduled_send.delivery_id AND o.status = 'parked' AND o.parked_at IS NOT NULL) AS delivery_outcome`

const deliverySentAtExpr = `(SELECT o.sent_at FROM comms_outbound o
	WHERE o.id = scheduled_send.delivery_id AND o.status = 'sent') AS sent_at`

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
