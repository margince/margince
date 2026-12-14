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

// BusinessCustomerLastInboundSQL is when the customer last wrote to link's
// account, in thread or a chat sharing a key with it. By BSUID and by phone are
// two threads. Keys are read from thread, so the offer and the send agree. Only
// this account's chats count, and a held message still opened the window.
func BusinessCustomerLastInboundSQL(thread, link string) string {
	return "GREATEST((SELECT max(i.occurred_at) FROM activity i WHERE i.thread_key = " + thread +
		" AND i.kind = 'message' AND i.direction = 'inbound'), (SELECT max(i.occurred_at) FROM activity i" +
		" JOIN channel_connection i_link ON i_link.id = i.business_chat_link_id" +
		" WHERE i.thread_key IN (SELECT kin.thread_key FROM activity kin WHERE kin.business_chat_link_id IS NOT NULL" +
		" AND kin.kind = 'message' AND kin.business_chat_customer_keys &&" +
		" (SELECT array_agg(DISTINCT own.key) FROM activity t CROSS JOIN LATERAL unnest(t.business_chat_customer_keys) AS own(key)" +
		" WHERE t.thread_key = " + thread + "))" +
		" AND i.kind = 'message' AND i.direction = 'inbound'" +
		" AND i_link.provider = " + link + ".provider AND i_link.account_id = " + link + ".account_id))"
}

// BusinessChatCustomerKey names one identity of a business chat's customer in
// business_chat_customer_keys. Capture writes it, and a reply finds its customer by it.
func BusinessChatCustomerKey(provider, scope, channelUserID string) string {
	sum := sha256.Sum256([]byte(ChannelRawSubjectKey(provider, scope, channelUserID)))
	return hex.EncodeToString(sum[:])
}
