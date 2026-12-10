// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

// BusinessLinkLiveSQL is "the channel_connection aliased link is connected and
// not archived". The reply offer, the staging lock and the send all ask it.
func BusinessLinkLiveSQL(link string) string {
	return link + ".status = 'connected' AND " + link + ".archived_at IS NULL"
}

// BusinessLinkMayReplySQL is "the account owner left the link the right to
// reply". A link that never said holds it.
func BusinessLinkMayReplySQL(link string) string {
	return link + ".business_can_reply IS DISTINCT FROM false"
}
