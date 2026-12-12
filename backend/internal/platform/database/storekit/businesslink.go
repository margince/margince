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

// BusinessCustomerLastInboundSQL is when the customer last wrote to the account
// of the channel_connection aliased link, in thread or under any of keys. The
// reply window runs from it. A WhatsApp customer who wrote by BSUID and then by
// phone has two threads, and either message opens the window. A phone key is
// the same under every account, so only messages to this account count. A held
// or archived message counts in both, since the network opened the window anyway.
func BusinessCustomerLastInboundSQL(thread, keys, link string) string {
	return "GREATEST((SELECT max(i.occurred_at) FROM activity i WHERE i.thread_key = " + thread +
		" AND i.kind = 'message' AND i.direction = 'inbound'), (SELECT max(i.occurred_at) FROM activity i" +
		" JOIN channel_connection i_link ON i_link.id = i.business_chat_link_id" +
		" WHERE i.business_chat_customer_keys && " + keys + " AND i.business_chat_link_id IS NOT NULL" +
		" AND i.kind = 'message' AND i.direction = 'inbound'" +
		" AND i_link.provider = " + link + ".provider AND i_link.account_id = " + link + ".account_id))"
}

// BusinessChatCustomerKey names one identity of a business chat's customer in
// business_chat_customer_keys. Capture writes it, and a reply finds its customer by it.
func BusinessChatCustomerKey(provider, scope, channelUserID string) string {
	sum := sha256.Sum256([]byte(ChannelRawSubjectKey(provider, scope, channelUserID)))
	return hex.EncodeToString(sum[:])
}
