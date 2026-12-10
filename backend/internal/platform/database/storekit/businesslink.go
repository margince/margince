// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"crypto/sha256"
	"encoding/hex"
)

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

// BusinessThreadLastInboundSQL is when the customer last wrote into the thread
// that the text expression thread names. The reply window runs from it.
func BusinessThreadLastInboundSQL(thread string) string {
	return "(SELECT max(i.occurred_at) FROM activity i WHERE i.thread_key = " + thread +
		" AND i.kind = 'message' AND i.direction = 'inbound')"
}

// BusinessChatCustomerKey names one identity of a business chat's customer in
// business_chat_customer_keys. Capture writes it, and a reply finds its customer by it.
func BusinessChatCustomerKey(provider, scope, channelUserID string) string {
	sum := sha256.Sum256([]byte(ChannelRawSubjectKey(provider, scope, channelUserID)))
	return hex.EncodeToString(sum[:])
}
