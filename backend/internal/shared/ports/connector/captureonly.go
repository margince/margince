// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package connector

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// CaptureOnlyConversationError refuses a reply into a conversation that is only
// read here, such as a forward or a colleague's own chat. Staff answer it
// in the provider's app. It maps to 422 and stages nothing.
type CaptureOnlyConversationError struct{ Provider string }

func (e *CaptureOnlyConversationError) Error() string {
	return "this " + e.Provider + " conversation is read-only here: it belongs to a linked business account, so reply in the " +
		e.Provider + " app"
}

// FieldFault refuses a send into a capture-only conversation.
func (e *CaptureOnlyConversationError) FieldFault() (field, code, message string) {
	return "id", "conversation_capture_only", e.Error()
}

// BusinessReplyRefusal is why a reply into a business conversation is refused.
type BusinessReplyRefusal string

// The refusals a business reply can meet. The contract's
// ActivityBusinessReply.refusal and the composer's copy list the same words.
const (
	BusinessReplyNotReader      BusinessReplyRefusal = "not_reader"
	BusinessReplyNeedsHuman     BusinessReplyRefusal = "needs_human"
	BusinessReplyNoReplyRight   BusinessReplyRefusal = "no_reply_right"
	BusinessReplyWindowClosed   BusinessReplyRefusal = "window_closed"
	BusinessReplyAccountOffline BusinessReplyRefusal = "account_offline"
)

var businessReplyRefusalText = map[BusinessReplyRefusal]string{
	BusinessReplyNotReader:      "only a member of this business account's reader team may reply as the account",
	BusinessReplyNeedsHuman:     "an assistant may draft this reply, but a member of the account's reader team sends it",
	BusinessReplyNoReplyRight:   "the account owner did not give the bot the right to reply, so answer in the provider's app",
	BusinessReplyWindowClosed:   "the provider's reply window for this chat has closed, so answer in the provider's app",
	BusinessReplyAccountOffline: "this business account is not connected, so nothing can be sent as it",
}

// BusinessReplyRefusals lists the refusals a business reply can meet, sorted.
func BusinessReplyRefusals() []BusinessReplyRefusal {
	return slices.Sorted(maps.Keys(businessReplyRefusalText))
}

// BusinessReplyRefusedError refuses a reply into a business conversation the
// network lets Margince answer, for a reason the sender can read. It maps to
// 422 and stages nothing.
type BusinessReplyRefusedError struct{ Reason BusinessReplyRefusal }

func (e *BusinessReplyRefusedError) Error() string { return businessReplyRefusalText[e.Reason] }

// FieldFault names the refusal, so the composer can say why Reply is off.
// Each code is spelled whole, so the Problem census can read it.
func (e *BusinessReplyRefusedError) FieldFault() (field, code, message string) {
	switch e.Reason {
	case BusinessReplyNotReader:
		return "id", "business_reply_not_reader", e.Error()
	case BusinessReplyNeedsHuman:
		return "id", "business_reply_needs_human", e.Error()
	case BusinessReplyNoReplyRight:
		return "id", "business_reply_no_reply_right", e.Error()
	case BusinessReplyWindowClosed:
		return "id", "business_reply_window_closed", e.Error()
	default:
		return "id", "business_reply_account_offline", e.Error()
	}
}

// SendPurpose says why a message goes into a chat.
type SendPurpose int

const (
	// PurposeReply is a reply a colleague or an agent writes to a conversation.
	PurposeReply SendPurpose = iota
	// PurposeClarification is the question a company account asks a colleague
	// about messages the colleague forwarded to it.
	PurposeClarification
)

// SendStanding is what the caller established about who a send
// involves. Each purpose reads only its own fields.
type SendStanding struct {
	// RecipientIsVerifiedMember: the clarification goes to a verified colleague.
	RecipientIsVerifiedMember bool
	// CustomerIsMember: the other side of the chat is a verified member's own
	// account, so a reply would reach a colleague and no customer.
	CustomerIsMember bool
	// SenderIsHuman: a signed-in human sends, not an agent.
	SenderIsHuman bool
	// SenderReadsAccount: the sender is a live member of the business
	// account's reader team.
	SenderReadsAccount bool
	// AccountLive: the account's link is connected.
	AccountLive bool
	// AccountMayReply: the account gave the link the right to reply.
	AccountMayReply bool
	// WindowOpen: the network still takes a reply into this conversation.
	WindowOpen bool
}

// AllowChannelSend is the one rule behind every refusal to send into a chat.
// A clarification goes only to a verified member of the workspace. A business
// reply needs a network that takes one (RepliesIntoBusinessChat) and a chat that
// is no member's own. It also needs a member of the account's reader team, and
// an open link and window.
// The send path, the agent's staging check and the clarification job all ask
// it, so nothing is staged that the send would refuse.
func AllowChannelSend(purpose SendPurpose, provider, threadKey string, standing SendStanding) error {
	if purpose == PurposeClarification {
		if standing.RecipientIsVerifiedMember {
			return nil
		}
		return ErrClarificationRecipient
	}
	if !IsCaptureOnlyThread(provider, threadKey) {
		return nil
	}
	switch {
	case !RepliesIntoBusinessChat(provider, threadKey), standing.CustomerIsMember:
		return &CaptureOnlyConversationError{Provider: provider}
	case !standing.SenderIsHuman:
		return &BusinessReplyRefusedError{Reason: BusinessReplyNeedsHuman}
	case !standing.SenderReadsAccount:
		return &BusinessReplyRefusedError{Reason: BusinessReplyNotReader}
	case !standing.AccountLive:
		return &BusinessReplyRefusedError{Reason: BusinessReplyAccountOffline}
	case !standing.AccountMayReply:
		return &BusinessReplyRefusedError{Reason: BusinessReplyNoReplyRight}
	case !standing.WindowOpen:
		return &BusinessReplyRefusedError{Reason: BusinessReplyWindowClosed}
	}
	return nil
}

// businessReplyWindows are the networks whose business conversations take a
// reply from Margince, each with how long after the customer's last message it
// still takes one. Zalo charges for a consultation message sent after 48 hours,
// so Margince stops there.
var businessReplyWindows = map[string]time.Duration{
	"telegram": 24 * time.Hour,
	"whatsapp": 24 * time.Hour,
	"zalo_oa":  48 * time.Hour,
}

// BusinessReplyWindow is how long after the customer's last message the
// network takes a reply sent as the business account. It is zero for a
// network that takes none.
func BusinessReplyWindow(provider string) time.Duration { return businessReplyWindows[provider] }

// BusinessReplyWindowOpen reports whether a reply still goes out at now. The
// staging check and the send ask it, so a reply that waited past it parks.
func BusinessReplyWindowOpen(provider string, lastInbound *time.Time, now time.Time) bool {
	return lastInbound != nil && now.Before(lastInbound.Add(BusinessReplyWindow(provider)))
}

// RepliesIntoBusinessChat reports whether a reply into this business
// conversation can go out through the account's own link. Only the current
// thread form counts: a retained forward keyed on its source names no account.
func RepliesIntoBusinessChat(provider, threadKey string) bool {
	_, _, ok := BusinessConversation(provider, threadKey)
	return ok && BusinessReplyWindow(provider) > 0
}

// ForwardThreadKey is the conversation a colleague's forward is filed under. It
// is the message's own, so a reply on it never reaches the chat it came through.
// A thread that is the forward's own already comes back as it is.
func ForwardThreadKey(provider, chatThread, sourceID string) string {
	if strings.HasSuffix(chatThread, sourceID) {
		return chatThread
	}
	if IsCaptureOnlyThread(provider, chatThread) {
		return chatThread + ":" + sourceID
	}
	return sourceID
}

// BusinessConversation splits a business thread key,
// "<provider>:biz:<account>:<conversation>", into its account and conversation.
func BusinessConversation(provider, threadKey string) (account, conversation string, ok bool) {
	rest, found := strings.CutPrefix(threadKey, provider+":"+CaptureOnlyThreadScope+":")
	if !found {
		return "", "", false
	}
	account, conversation, found = strings.Cut(rest, ":")
	if !found || account == "" || conversation == "" || strings.Contains(conversation, ":") {
		return "", "", false
	}
	return account, conversation, true
}
