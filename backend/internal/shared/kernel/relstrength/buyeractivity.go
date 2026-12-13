// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package relstrength

// What counts as buyer activity: the one test the brief's momentum, the
// dismissed-deal return and the snooze lift ask. Noise is not activity. The
// seller's own mail, a system's mail and a call nobody answered say nothing
// about the buyer, so none of them moves a deal.

// OwnMessageSQL admits a message we sent. An email or chat message with no
// direction is not ours: mail of unknown provenance is never dropped without proof.
func OwnMessageSQL(alias string) string {
	return "(" + alias + ".kind IN ('" + kindEmail + "','" + kindMessage + "') AND " + "coalesce(" + alias + ".direction, '') = 'outbound')"
}

// BuyerActivitySQL admits an activity row that shows the buyer's side moved at
// now. It is an exchange (InteractionCountsAtSQL) that a human wrote and that
// the seller did not send. A meeting counts once it took place, and a call when
// it reached somebody. A newsletter, a delivery notice and an invitation do not.
func BuyerActivitySQL(alias, now string) string {
	return "(" + InteractionCountsAtSQL(alias, now) + " AND NOT " + OwnMessageSQL(alias) + ")"
}

// BuyerReplySQL admits a message the buyer sent us: buyer activity that came in.
func BuyerReplySQL(alias, now string) string {
	return "(" + BuyerActivitySQL(alias, now) + " AND " + alias + ".direction = 'inbound' AND " +
		alias + ".kind IN ('" + kindEmail + "','" + kindMessage + "'))"
}
