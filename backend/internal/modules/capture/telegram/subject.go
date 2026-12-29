// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegram

// Whose account an update is about, decided BEFORE anything is persisted
// (design §10). The poller writes the verbatim update — numeric sender id,
// handle, names, message text — as the only copy of the message, and it does so
// before any domain code has classified the update at all. So the one question
// that has to be answerable at that moment, without a database read of the
// payload and without decoding it twice downstream, is which channel account the
// update belongs to: an installation that has erased a human may not go on
// storing their words because the refusal happens to sit further down the
// pipeline.
//
// This is the same identity Normalize and ParseMembership resolve, read from
// the same two places, and it is pure for the same reason they are.

import (
	"encoding/json"
	"fmt"
	"slices"
)

// AllowedUpdates narrows what the poller asks Telegram for. It asks for seven kinds.
//   - message: what a contact writes.
//   - business_message: a message in a chat of a linked Telegram Business account,
//     written by the customer or by the owner from their own app.
//   - edited_message and edited_business_message: new text for one of those.
//   - deleted_business_messages: messages of a business chat that were deleted.
//   - my_chat_member: a contact blocked or unblocked the bot.
//   - business_connection: a business account owner linked or unlinked the bot.
//
// Any other kind has no reader here, so asking for it only costs bandwidth.
//
// It lives beside subjectEnvelope because both must name the same set. A kind
// subscribed here with no arm in InScopeSubjects is dropped silently at ingress,
// which reads like a bot nobody is messaging. A business_connection has an arm
// that names no subject, because it carries no customer.
func AllowedUpdates() []string {
	return []string{
		"message", "business_message", "edited_message", "edited_business_message", "deleted_business_messages",
		"my_chat_member", "business_connection",
	}
}

// subjectEnvelope decodes only the update kinds this connector subscribes to
// (AllowedUpdates), each narrowed to the object the account id is read from.
type subjectEnvelope struct {
	Message               *telegramMessage         `json:"message"`
	BusinessMessage       *telegramMessage         `json:"business_message"`
	EditedMessage         *telegramMessage         `json:"edited_message"`
	EditedBusinessMessage *telegramMessage         `json:"edited_business_message"`
	DeletedBusiness       *deletedBusinessMessages `json:"deleted_business_messages"`
	MyChatMember          *chatMemberUpdated       `json:"my_chat_member"`
	// BusinessConnection is decoded so every subscribed kind has an arm. It
	// names no customer, so that arm answers no subject.
	BusinessConnection *businessConnectionPayload `json:"business_connection"`
}

// InScopeSubjects returns the channel_user_id of every account one verbatim
// Telegram update is about — the value contact_channel_identity is keyed on and
// the erasure suppression list hashes — and returns NONE for an update this
// connector does not capture.
//
// An empty result is therefore the poller's whole refusal test, and the reason
// this function answers scope and subject together rather than leaving the scope
// decision to the worker that normalizes the payload later.
// A record this connector captures always names a human the erasure and SAR
// lanes can reach it by: they drive off contact_channel_identity, which only a
// captured record ever creates. An update outside that scope names nobody
// those lanes can reach, so a verbatim copy of it would sit in raw_capture —
// sender id, handle, first and last name, full message text — beyond the reach
// of any later Art. 17 request, with no retention sweep to age it out.
// Refusing to persist is the only point at which that data can be kept out.
//
// Out of scope, and each for a reason the domain already states:
//   - a non-private chat, because design §1 puts group chats out of scope and
//     the connector could neither read nor answer one (normalize.go's
//     chatTypePrivate);
//   - an update Telegram names no account for — an anonymous group admin posts
//     under sender_chat, leaving `from` absent and the id 0, which is not an
//     account any human owns, and neither is a negative id, which is how
//     Telegram numbers chats rather than users;
//   - an update kind outside the subscription, or one carrying two kinds, which
//     is not a shape the Bot API posts.
//
// The reads are the ones the domain already makes, not every user object in the
// payload. A message's subjects are its sender (`message.from`) and the named
// authors of what it forwards or answers (withQuotedAuthors). A my_chat_member update's
// subject is the private chat, whose id is the customer's own.
// `new_chat_member.user` there is the bot (membership.go).
func InScopeSubjects(update []byte) ([]string, error) {
	var env subjectEnvelope
	if err := json.Unmarshal(update, &env); err != nil {
		return nil, fmt.Errorf("telegram: decoding the update to read its subject account: %w", err)
	}
	if env.BusinessConnection != nil || env.kindCount() != 1 {
		return nil, nil
	}
	switch {
	case env.BusinessMessage != nil || env.EditedBusinessMessage != nil:
		// The customer is the chat, whoever typed: the owner's own replies have
		// the owner as sender, and the owner is not the contact kept.
		// A message with no addressable sender is refused as the bot's are, so
		// it is never stored without a subject to reach it by.
		msg := env.BusinessMessage
		if msg == nil {
			msg = env.EditedBusinessMessage
		}
		if msg.From.ID <= 0 {
			return nil, nil
		}
		return withQuotedAuthors(subjectOf(msg.Chat, msg.Chat.ID), msg), nil
	case env.DeletedBusiness != nil:
		// A deletion names the chat and no sender. The chat is the customer.
		return subjectOf(env.DeletedBusiness.Chat, env.DeletedBusiness.Chat.ID), nil
	case env.Message != nil || env.EditedMessage != nil:
		msg := env.Message
		if msg == nil {
			msg = env.EditedMessage
		}
		return withQuotedAuthors(subjectOf(msg.Chat, msg.From.ID), msg), nil
	case env.MyChatMember != nil:
		// The chat IS the subject of a membership report, so its id is read
		// twice here: once as the scope gate, once as the account.
		return subjectOf(env.MyChatMember.Chat, env.MyChatMember.Chat.ID), nil
	default:
		return nil, nil
	}
}

// kindCount is how many update kinds the envelope carries. The Bot API posts
// one, so any other count is no shape this connector captures.
func (e subjectEnvelope) kindCount() int {
	count := 0
	for _, present := range []bool{
		e.Message != nil, e.BusinessMessage != nil, e.EditedMessage != nil, e.EditedBusinessMessage != nil,
		e.DeletedBusiness != nil, e.MyChatMember != nil,
	} {
		if present {
			count++
		}
	}
	return count
}

// subjectOf answers for one update kind: the account, when the chat is one this
// connector captures and Telegram named an account at all; nothing otherwise.
//
// The account test is the sign test Normalize's identity mint applies, and the
// two must stay identical: this function decides what the POLLER persists and
// Normalize decides what is captured, so an id admitted here and refused there
// is a verbatim payload in the only-copy store with no contact_channel_identity
// the erasure or SAR lanes could ever reach it by.
func subjectOf(chat telegramChat, account int64) []string {
	if !chat.isPrivate() || account <= 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d", account)}
}

// withQuotedAuthors adds the accounts that wrote what the message forwards or
// answers, because the update holds their words and names too. They follow the
// message's own account. An update that is out of scope gains nothing.
func withQuotedAuthors(subjects []string, msg *telegramMessage) []string {
	if len(subjects) == 0 {
		return subjects
	}
	origins := []*telegramForwardOrigin{msg.ForwardOrigin}
	if msg.ReplyToMessage != nil {
		origins = append(origins, msg.ReplyToMessage.ForwardOrigin)
	}
	if msg.ExternalReply != nil {
		origins = append(origins, msg.ExternalReply.Origin)
	}
	for _, origin := range origins {
		forward := chatForward(origin)
		if forward != nil && forward.Author != nil && !slices.Contains(subjects, forward.Author.UserID) {
			subjects = append(subjects, forward.Author.UserID)
		}
	}
	return subjects
}
